'use strict';

const test = require('node:test');
const assert = require('node:assert/strict');
const {readFileSync} = require('node:fs');
const {join} = require('node:path');
const vm = require('node:vm');

const source = readFileSync(join(__dirname, '../assets/app.js'), 'utf8');
const adb = {ADB: 'adb', JavaHome: '', SDK: ''};
const complete = {...adb, JavaHome: 'jdk', SDK: 'sdk'};
const receiver = {package: 'com.rdx.fullscreen.usbhelper', path: 'build/receiver.apk', sha256: 'a'.repeat(64)};
const car = {compatible: true, model: 'TestUnit', api: 22};

// Run the packaged wizard logic with a local stand-in for Wails. No browser,
// SDK download, signed APK, USB device or network access is required.
async function wizard({
  tools = {...adb, ADB: ''}, nix = false, answers = [], fullResult = complete,
  folders = ['project'], buildErrors = [], reviewHash = receiver.sha256,
} = {}) {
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
    Choose(kind) {
      assert.equal(kind, 'project');
      assert.ok(folders.length, 'Unexpected project chooser');
      return folders.shift();
    },
    Run({action, ticket, target}) {
      calls.push(action);
      switch (action) {
        case 'doctor': return {result: {tools}};
        case 'setup-adb': case 'setup': case 'install':
          assert.equal(pending, undefined);
          pending = {action, ticket: action + '-review-' + calls.length};
          if (action === 'install') {
            assert.equal(target, 'hackura');
            return {result: {car, ticket: pending.ticket, apk: {...receiver, sha256: reviewHash}}};
          }
          return {result: {tools, ticket: pending.ticket}};
        case 'confirm': case 'cancel':
          assert.ok(pending);
          assert.equal(ticket, pending.ticket);
          if (action === 'confirm' && pending.action === 'setup') tools = fullResult;
          if (action === 'confirm' && pending.action === 'setup-adb') tools = adb;
          pending = undefined;
          return {result: {tools}};
        case 'verify':
          assert.equal(target, 'diagnostic');
          return {result: {tools, apk: {package: 'org.rdxresearch.diagnostics'}}};
        case 'build': {
          assert.equal(target, 'hackura');
          const error = buildErrors.shift();
          return error ? {result: {}, error} : {result: {apk: {...receiver}}};
        }
        case 'check': return {result: {tools, car}};
        case 'compat': return {result: {car, report: 'report.json'}};
        default: assert.fail('Unexpected operation ' + action);
      }
    },
  };
  const window = {go: {main: {Installer}}, runtime: {EventsOn() {}}, addEventListener() {}};
  const document = {getElementById: element, addEventListener() {}};
  const ui = vm.runInNewContext(source + '\n({start, showStep, act, now})', {window, document});
  await ui.start();
  function click(key) {
    const html = nodes.page.innerHTML + nodes.actions.innerHTML;
    const button = html.match(new RegExp('<button[^>]*data-action="' + key + '"[^>]*>'));
    assert.ok(button, 'Missing button ' + key);
    assert.doesNotMatch(button[0], /\bdisabled\b/);
    return ui.act(key);
  }
  return {...ui, click, calls, prompts, nodes};
}

async function receiverWizard(options) {
  const ui = await wizard({tools: complete, ...options});
  for (const action of ['next', 'next', 'connect', 'compat', 'next', 'hackura']) await ui.click(action);
  assert.equal(ui.now.step, 4);
  assert.equal(ui.now.report, 'report.json');
  return ui;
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
  assert.match(ui.nodes.page.innerHTML, /data-action="verify"/);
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

test('Hackura requires a project folder, and changing projects invalidates the build', async () => {
  const ui = await receiverWizard({folders: ['', 'first-project', 'second-project']});
  assert.doesNotMatch(ui.nodes.page.innerHTML, /data-action="(apk|verify)"/);
  await ui.click('project'); // User dismissed the folder picker.
  assert.match(ui.nodes.page.innerHTML, /data-action="build"[^>]*disabled/);
  await ui.click('project');
  assert.match(ui.nodes.page.innerHTML, /first-project/);
  await ui.click('build');
  assert.equal(ui.now.package.sha256, receiver.sha256);
  await ui.click('project');
  assert.match(ui.nodes.page.innerHTML, /second-project/);
  assert.equal(ui.now.package, null);
  assert.match(ui.nodes.actions.innerHTML, /data-action="install"[^>]*disabled/);
});

test('building waits for SDK consent and a separate review protects installation', async () => {
  const ui = await receiverWizard({tools: adb, answers: ['cancel', 'agree']});
  await ui.click('project');
  await ui.click('build');
  assert.equal(ui.now.package, null);
  assert.ok(!ui.calls.includes('build') && !ui.calls.includes('confirm'));
  await ui.click('build');
  assert.deepEqual(ui.calls.slice(-4), ['agree', 'setup', 'confirm', 'build']);
  assert.doesNotMatch(ui.nodes.page.innerHTML, /data-action="(apk|verify)"/);
  assert.match(ui.nodes.page.innerHTML, /receiver\.apk/);
  await ui.click('install');
  assert.equal(ui.now.step, 5);
  assert.ok(ui.nodes.page.innerHTML.includes(receiver.sha256));
  assert.equal(ui.calls.at(-1), 'install');
  await ui.click('cancel');
  assert.equal(ui.now.step, 4);
  await ui.click('install');
  await ui.click('confirm');
  assert.deepEqual(ui.calls.slice(-4), ['install', 'cancel', 'install', 'confirm']);
  assert.equal(ui.now.step, 6);
});

test('a failed rebuild leaves no previous receiver ready for installation', async () => {
  const ui = await receiverWizard({buildErrors: [null, 'Build failed']});
  await ui.click('project');
  await ui.click('build');
  assert.ok(ui.now.package);
  await assert.rejects(ui.click('build'), /Build failed/);
  assert.equal(ui.now.package, null);
  assert.match(ui.nodes.actions.innerHTML, /data-action="install"[^>]*disabled/);
});

test('a changed receiver digest cancels review before the user can install', async () => {
  const ui = await receiverWizard({reviewHash: 'b'.repeat(64)});
  await ui.click('project');
  await ui.click('build');
  await assert.rejects(ui.click('install'), /changed/i);
  assert.deepEqual(ui.calls.slice(-2), ['install', 'cancel']);
  assert.equal(ui.now.package, null);
  assert.equal(ui.now.review, null);
});

test('incomplete tool setup blocks a receiver build', async () => {
  const ui = await receiverWizard({tools: adb, answers: ['agree'], fullResult: adb});
  await ui.click('project');
  await assert.rejects(ui.click('build'), /tools are still missing/i);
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
