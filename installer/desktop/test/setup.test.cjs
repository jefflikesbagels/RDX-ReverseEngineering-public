'use strict';

const test = require('node:test');
const assert = require('node:assert/strict');
const {readFileSync} = require('node:fs');
const {join} = require('node:path');
const vm = require('node:vm');

const source = readFileSync(join(__dirname, '../assets/app.js'), 'utf8');
const adb = {ADB: 'adb', JavaHome: '', SDK: ''};
const complete = {...adb, JavaHome: 'jdk', SDK: 'sdk'};

// Run the packaged wizard logic with a local stand-in for Wails. No browser,
// SDK download, signed APK, USB device or network access is required.
async function wizard({tools = {...adb, ADB: ''}, nix = false, answers = [], fullResult = complete} = {}) {
  const calls = [], prompts = [], nodes = {};
  const element = id => nodes[id] ??= {};
  nodes.modal = {
    showModal() {
      if (!this.innerHTML.includes('id="agree"')) return nodes.decline.onclick();
      prompts.push(this.innerHTML);
      const answer = answers.shift();
      assert.ok(answer, 'Unexpected request to download tools');
      if (answer === 'full') {
        assert.match(this.innerHTML, /id="includeAPK"/);
        element('includeAPK').checked = true;
      }
      const button = answer === 'cancel' ? 'decline' : 'agree';
      calls.push(button);
      nodes[button].onclick();
    },
    close(value) { this.returnValue = value; this.onclose(); },
  };
  let pending;
  const Installer = {
    Settings: () => ({nix, home: 'workspace', root: 'workspace'}),
    Run({action, ticket}) {
      calls.push(action);
      switch (action) {
        case 'doctor': return {result: {tools}};
        case 'setup-adb': case 'setup':
          pending = action;
          return {result: {tools, ticket: action + '-review'}};
        case 'confirm':
          assert.ok(pending);
          assert.equal(ticket, pending + '-review');
          tools = pending === 'setup' ? fullResult : adb;
          pending = undefined;
          return {result: {tools}};
        case 'verify': return {result: {tools, apk: {package: 'test'}}};
        case 'check': return {result: {tools, car: {compatible: true}}};
        default: assert.fail('Unexpected operation ' + action);
      }
    },
  };
  const window = {go: {main: {Installer}}, runtime: {EventsOn() {}}, addEventListener() {}};
  const document = {getElementById: element, addEventListener() {}};
  const ui = vm.runInNewContext(source + '\n({start, showStep, act, now})', {window, document});
  await ui.start();
  return {...ui, calls, prompts, nodes};
}

test('Get started offers ADB only, and cached ADB suppresses the prompt', async () => {
  const ui = await wizard({answers: ['agree']});
  await ui.act('next');
  assert.match(ui.prompts[0], /Android SDK terms/);
  assert.doesNotMatch(ui.prompts[0], /<input[^>]*checked/);
  assert.deepEqual(ui.calls, ['doctor', 'agree', 'setup-adb', 'confirm']);
  assert.equal(ui.now.tools.ADB, adb.ADB);
  assert.equal(ui.now.tools.JavaHome, '');
  await ui.showStep(0);
  await ui.act('next');
  assert.equal(ui.prompts.length, 1);
});

test('users can prepare the full receiver toolchain in the first prompt', async () => {
  const ui = await wizard({answers: ['full']});
  await ui.showStep(1);
  assert.deepEqual(ui.calls, ['doctor', 'agree', 'setup', 'confirm']);
  assert.equal(ui.now.tools.SDK, complete.SDK);
});

test('declining leaves the connection blocked and permits an explicit retry', async () => {
  const ui = await wizard({answers: ['cancel', 'agree']});
  await ui.showStep(1);
  assert.deepEqual(ui.calls, ['doctor', 'decline']);
  assert.match(ui.nodes.actions.innerHTML, /data-action="next"[^>]*disabled/);
  await ui.act('setup');
  assert.equal(ui.now.tools.ADB, adb.ADB);
  assert.doesNotMatch(ui.nodes.actions.innerHTML, /data-action="next"[^>]*disabled/);
});

test('Try Diagnostics and bundled verification do not require any tools', async () => {
  const ui = await wizard();
  await ui.act('try');
  await ui.showStep(4);
  await ui.act('verify');
  assert.deepEqual(ui.calls, ['verify', 'verify']);
});

test('NixOS never starts external tool downloads', async () => {
  const ui = await wizard({nix: true});
  await ui.showStep(1);
  assert.deepEqual(ui.calls, ['doctor']);
  assert.match(ui.nodes.page.innerHTML, /data-action="nix"/);
});

test('preparing a receiver with ADB already present is opt-in', async () => {
  const ui = await wizard({tools: adb, answers: ['agree']});
  await ui.showStep(1);
  assert.deepEqual(ui.calls, ['doctor']);
  await ui.act('prepare');
  assert.deepEqual(ui.calls.slice(-3), ['agree', 'setup', 'confirm']);
});

test('receiver verification waits for approved setup and stops on cancel', async () => {
  const ui = await wizard({tools: adb, answers: ['cancel', 'agree']});
  await ui.showStep(1);
  await ui.showStep(4);
  await ui.act('hackura');
  ui.now.path = 'receiver.apk';
  await ui.act('verify');
  assert.equal(ui.now.package, null);
  assert.ok(!ui.calls.includes('verify') && !ui.calls.includes('confirm'));
  await ui.act('verify');
  assert.deepEqual(ui.calls.slice(-4), ['agree', 'setup', 'confirm', 'verify']);
});

test('incomplete tool setup blocks a receiver build', async () => {
  const ui = await wizard({tools: adb, answers: ['agree'], fullResult: adb});
  await ui.showStep(4);
  await ui.act('hackura');
  await assert.rejects(ui.act('build'), /tools are still missing/i);
  assert.deepEqual(ui.calls.slice(-3), ['agree', 'setup', 'confirm']);
  assert.equal(ui.now.package, null);
});

test('Manage checks require ADB alone and wait for consent', async () => {
  const ui = await wizard({answers: ['cancel', 'agree']});
  await ui.act('manage');
  await ui.act('check');
  assert.ok(!ui.calls.includes('check') && !ui.calls.includes('confirm'));
  await ui.act('check');
  assert.deepEqual(ui.calls.slice(-4), ['agree', 'setup-adb', 'confirm', 'check']);
});
