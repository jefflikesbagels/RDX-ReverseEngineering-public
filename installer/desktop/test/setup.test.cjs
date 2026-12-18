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
const incomplete = {source: true, ready: false, version: '1.0', missing: ['Receiver assets (assets/)', 'Libraries (libs/<abi>/)']};
const ready = {...incomplete, ready: true, missing: []};
const input = 'synthetic test input';

// Run the packaged wizard logic with a local stand-in for Wails. No browser,
// SDK download, signed APK, USB device or network access is required.
async function wizard({
  tools = {...adb, ADB: ''}, nix = false, answers = [], fullResult = complete,
  project = incomplete, buildErrors = [], reviewHash = receiver.sha256,
  installed = false, keyMode = 'none', unlocked = false, identityReplies = [],
} = {}) {
  const calls = [], prompts = [], nodes = {};
  const car = {compatible: true, model: 'TestUnit', api: 22, hackura: installed};
  const element = id => nodes[id] ??= {};
  nodes.modal = {
    showModal() {
      if (!this.innerHTML.includes('id="agree"')) return nodes.decline.onclick();
      prompts.push(this.innerHTML);
      const answer = answers.shift();
      assert.ok(answer, 'Unexpected wizard prompt');
      if (answer === 'full') {
        assert.match(this.innerHTML, /id="includeAPK"/);
        element('includeAPK').checked = true;
      }
      for (const id of ['secret', 'repeat', 'alias']) {
        if (this.innerHTML.includes('id="' + id + '"')) {
          element(id).value = id === 'alias' ? 'example' : input;
        }
      }
      if (answer === 'mismatch') element('repeat').value = input + 'x';
      const button = answer === 'cancel' ? 'decline' : 'agree';
      calls.push(button);
      nodes[button].onclick();
    },
    close(value) { this.returnValue = value; this.onclose(); },
  };
  let pending;
  const Installer = {
    Settings: () => ({nix, home: 'workspace', root: 'workspace', project, keyMode, unlocked}),
    Identity(action, password, alias, passphrase) {
      calls.push('Identity.' + action);
      const usePassphrase = ['save', 'unlock', 'backup', 'restore'].includes(action);
      assert.ok(usePassphrase || ['prepare', 'cancel', 'legacy', 'kit'].includes(action), 'Unexpected signing action ' + action);
      assert.equal(password, action === 'legacy' ? input : '');
      assert.equal(alias, action === 'legacy' ? 'example' : '');
      assert.equal(passphrase, usePassphrase ? input : '');
      const reply = identityReplies.shift() ?? {};
      if (!reply.need && !reply.cancelled && !reply.error && !['backup', 'cancel'].includes(action)) {
        if (action === 'save') keyMode = 'passphrase';
        else if (keyMode === 'none') keyMode = 'system';
        unlocked = true;
      }
      return reply;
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
        case 'compile': case 'build': {
          assert.ok(project.source);
          assert.equal(action, project.ready ? 'build' : 'compile');
          assert.ok(tools.JavaHome && tools.SDK);
          assert.equal(target, 'hackura');
          const error = buildErrors.shift();
          if (error) return {result: {}, error};
          if (action === 'compile') return {result: {summary: 'Compiled the included source.'}};
          return {result: {apk: {...receiver}}};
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
  const ui = await wizard({tools: complete, project: ready, ...options});
  for (const action of ['next', 'next', 'connect', 'compat', 'next', 'hackura']) await ui.click(action);
  assert.equal(ui.now.step, 4);
  assert.equal(ui.now.report, 'report.json');
  return ui;
}

test('initial public setup offers only ADB, and cached ADB suppresses the prompt', async () => {
  const ui = await wizard({answers: ['agree']});
  await ui.act('next');
  assert.match(ui.prompts[0], /Android SDK terms/);
  assert.doesNotMatch(ui.prompts[0], /includeAPK|Include Hackura APK tools|JDK 17/);
  assert.doesNotMatch(ui.nodes.page.innerHTML, /data-action="prepare"|Prepare Hackura/);
  assert.doesNotMatch(ui.nodes.page.innerHTML, /data-action="(kit|legacy|restore|backup)"/);
  assertNoImports(ui);
  await ui.act('prepare'); // A stale full-setup action cannot request the SDK either.
  assert.deepEqual(ui.calls, ['doctor', 'agree', 'setup-adb', 'confirm']);
  assert.equal(ui.now.tools.ADB, adb.ADB);
  assert.equal(ui.now.tools.JavaHome, '');
  await ui.showStep(0);
  await ui.act('next');
  assert.equal(ui.prompts.length, 1);
});

test('users can prepare the full receiver toolchain in the first prompt', async () => {
  const ui = await wizard({project: ready, answers: ['full']});
  await ui.showStep(1);
  assert.doesNotMatch(ui.prompts[0], /<input[^>]*checked/);
  assert.deepEqual(ui.calls, ['doctor', 'agree', 'setup', 'confirm']);
  assert.equal(ui.now.tools.SDK, complete.SDK);
});

test('declining leaves the connection blocked and permits an explicit retry', async () => {
  const ui = await wizard({answers: ['cancel', 'agree']});
  await ui.showStep(1);
  assert.deepEqual(ui.calls, ['doctor', 'decline']);
  assert.match(ui.nodes.actions.innerHTML, /data-action="next"[^>]*disabled/);
  await ui.act('setup');
  assert.deepEqual(ui.calls.slice(-3), ['agree', 'setup-adb', 'confirm']);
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
  const ui = await wizard({nix: true, answers: ['agree']});
  await ui.showStep(1);
  assert.deepEqual(ui.calls, ['doctor']);
  assert.match(ui.nodes.page.innerHTML, /data-action="nix"/);
  await assert.rejects(ui.click('build'), /Nix development shell/);
  assert.deepEqual(ui.calls, ['doctor', 'agree', 'doctor']);
  assertCompileOnly(ui);
});

test('preparing a receiver with ADB already present is opt-in', async () => {
  const ui = await wizard({tools: adb, project: ready, answers: ['agree']});
  await ui.showStep(1);
  assert.deepEqual(ui.calls, ['doctor']);
  await ui.act('prepare');
  assert.deepEqual(ui.calls.slice(-3), ['agree', 'setup', 'confirm']);
});

function assertNoImports(ui) {
  const html = ui.nodes.page.innerHTML + ui.nodes.actions.innerHTML;
  assert.doesNotMatch(html, /data-action="(apk|default|zip|project|import)"/);
  assert.doesNotMatch(html, /\bimport\b|choose (a )?folder/i);
}

test('the installer presents its bundled receiver source without asking for files', async () => {
  assert.ok(!source.includes('bridge.Choose'), 'The wizard must not call the file chooser');
  const ui = await wizard({tools: complete, project: ready});
  await ui.click('next');
  assertNoImports(ui);
  assert.match(ui.nodes.page.innerHTML, /Receiver source/);
  assert.ok(ui.nodes.page.innerHTML.includes(ready.version));
  assert.match(ui.nodes.page.innerHTML, /Included/);
  assert.deepEqual(ui.calls, ['doctor']);
  await ui.act('manage');
  assertNoImports(ui);
});

function assertCompileOnly(ui) {
  assert.equal(ui.now.package, null);
  assert.equal(ui.now.review, null);
  assert.ok(!ui.calls.some(call => call.startsWith('Identity.') || call === 'install' || call === 'build'));
  assert.doesNotMatch(ui.nodes.actions.innerHTML, /data-action="install"(?![^>]*disabled)/);
}

test('Build Hackura on Computer offers a local compile without a connected head unit', async () => {
  const ui = await wizard({tools: adb, answers: ['agree', 'agree']});
  await ui.click('next');
  assert.match(ui.nodes.page.innerHTML, /Build Hackura/);
  await ui.click('build');
  assert.match(ui.prompts[0], /Build the included source\?/);
  assert.match(ui.prompts[0], /cannot produce .*APK or install/i);
  assert.match(ui.prompts[1], /Android SDK terms/);
  assert.deepEqual(ui.calls, ['doctor', 'agree', 'doctor', 'agree', 'setup', 'confirm', 'compile']);
  assert.equal(ui.now.step, 1);
  assert.equal(ui.nodes.feedback.textContent, 'Compiled the included source.');
  assertCompileOnly(ui);
});

test('declining either the compile warning or SDK terms prevents downloads and compilation', async () => {
  const ui = await wizard({tools: adb, answers: ['cancel', 'agree', 'cancel']});
  await ui.click('next');
  await ui.click('build');
  assert.deepEqual(ui.calls, ['doctor', 'decline']);
  await ui.click('build');
  assert.deepEqual(ui.calls, ['doctor', 'decline', 'agree', 'doctor', 'decline']);
  assertCompileOnly(ui);
});

test('the Application page compiles without signing and keeps Diagnostics available', async () => {
  const ui = await receiverWizard({project: incomplete, installed: true, answers: ['agree']});
  assertNoImports(ui);
  assert.doesNotMatch(ui.nodes.page.innerHTML, /data-action="(kit|legacy|restore|backup)"/);
  assert.match(ui.nodes.page.innerHTML, /Build Hackura/);
  await ui.click('build');
  assert.deepEqual(ui.calls.slice(-3), ['agree', 'doctor', 'compile']);
  assert.equal(ui.now.step, 4);
  await ui.act('install'); // A stale review request must never install a compile-only build.
  assertCompileOnly(ui);
  await ui.click('diagnostic');
  await ui.click('verify');
  assert.equal(ui.calls.at(-1), 'verify');
});

test('a compile error leaves the user on the same page without an installation option', async () => {
  const ui = await receiverWizard({project: incomplete, answers: ['agree'], buildErrors: ['Compile failed']});
  await assert.rejects(ui.click('build'), /Compile failed/);
  assert.equal(ui.now.step, 4);
  assertCompileOnly(ui);
});

test('the public bundle can back up an existing key without offering recovery', async () => {
  const ui = await wizard({tools: adb, keyMode: 'system', unlocked: true, answers: ['agree']});
  await ui.click('next');
  assert.doesNotMatch(ui.nodes.page.innerHTML, /data-action="(kit|legacy|restore)"/);
  await ui.click('backup');
  assert.deepEqual(ui.calls, ['doctor', 'agree', 'Identity.backup']);
});

test('a complete project alone cannot start a build without a checked head unit', async () => {
  const ui = await wizard({tools: complete, project: ready});
  await ui.showStep(4);
  await ui.act('hackura');
  assert.match(ui.nodes.page.innerHTML, /data-action="build"[^>]*disabled/);
  assert.equal(ui.calls.length, 0);
});

test('a signed build opens review automatically and cancelling permits a fresh review', async () => {
  const ui = await receiverWizard({tools: adb, answers: ['cancel', 'agree']});
  await ui.click('build');
  assert.equal(ui.now.package, null);
  assert.ok(!ui.calls.includes('build') && !ui.calls.includes('confirm') && !ui.calls.includes('Identity.prepare'));
  await ui.click('build');
  assert.deepEqual(ui.calls.slice(-7), ['doctor', 'agree', 'setup', 'confirm', 'Identity.prepare', 'build', 'install']);
  assertNoImports(ui);
  assert.doesNotMatch(ui.nodes.page.innerHTML, /data-action="verify"/);
  assert.match(ui.nodes.page.innerHTML, /receiver\.apk/);
  assert.equal(ui.now.step, 5);
  assert.ok(ui.nodes.page.innerHTML.includes(receiver.sha256));
  const ticket = ui.now.review.ticket;
  await ui.click('cancel');
  assert.equal(ui.now.step, 4);
  assert.equal(ui.now.review, null);
  await ui.click('install');
  assert.notEqual(ui.now.review.ticket, ticket);
  await ui.click('confirm');
  assert.deepEqual(ui.calls.slice(-4), ['install', 'cancel', 'install', 'confirm']);
  assert.equal(ui.now.step, 6);
});

test('cancelling passphrase protection discards the pending key and prevents a build', async () => {
  const ui = await receiverWizard({answers: ['cancel'], identityReplies: [{need: 'save'}]});
  await ui.click('build');
  assert.deepEqual(ui.calls.slice(-3), ['Identity.prepare', 'decline', 'Identity.cancel']);
  assert.equal(ui.now.package, null);
  assert.match(ui.nodes.actions.innerHTML, /data-action="install"[^>]*disabled/);
});

for (const need of ['save', 'unlock']) {
  test('a receiver build waits for passphrase ' + need, async () => {
    const ui = await receiverWizard({
      keyMode: need === 'save' ? 'none' : 'passphrase',
      answers: ['agree'], identityReplies: [{need}],
    });
    await ui.click('build');
    assert.match(ui.prompts[0], /id="secret"/);
    assert.equal(ui.prompts[0].includes('id="repeat"'), need === 'save');
    assert.deepEqual(ui.calls.slice(-5), ['Identity.prepare', 'agree', 'Identity.' + need, 'build', 'install']);
    assert.equal(ui.nodes.secret.value, '');
    assert.ok(!ui.nodes.page.innerHTML.includes(input));
  });
}

test('missing or unreadable saved keys disable the build even on a new head unit', async () => {
  for (const keyMode of ['missing', 'error']) {
    const ui = await receiverWizard({keyMode});
    assert.match(ui.nodes.page.innerHTML, /data-action="build"[^>]*disabled/);
    assert.ok(!ui.calls.includes('Identity.prepare'));
  }
});

test('a signing error blocks the build and cannot leave an installable package', async () => {
  const ui = await receiverWizard({keyMode: 'system', identityReplies: [{error: 'Signing unavailable'}]});
  await assert.rejects(ui.click('build'), /Signing unavailable/);
  assert.equal(ui.calls.at(-1), 'Identity.prepare');
  assert.equal(ui.now.package, null);
});

test('updates require the original key before the build can proceed', async () => {
  const ui = await receiverWizard({installed: true, answers: ['agree']});
  assert.match(ui.nodes.page.innerHTML, /data-action="build"[^>]*disabled/);
  assertNoImports(ui);
  assert.match(ui.nodes.page.innerHTML, /Restore backup/);
  await ui.click('restore');
  await ui.click('build');
  assert.ok(ui.calls.includes('Identity.restore'));
  assert.deepEqual(ui.calls.slice(-2), ['build', 'install']);
});

test('a backup requires a repeated passphrase and does not start a build', async () => {
  const ui = await receiverWizard({keyMode: 'system', unlocked: true, answers: ['mismatch', 'agree']});
  await ui.click('backup');
  assert.match(ui.prompts[0], /id="repeat"/);
  assert.deepEqual(ui.calls.slice(-3), ['agree', 'agree', 'Identity.backup']);
  assert.equal(ui.nodes.repeat.value, '');
});

for (const [action, label] of [['legacy', 'older keystore'], ['kit', 'tester kit']]) {
  test(label + ' recovery requires consent and only restores a signing key', async () => {
    const ui = await receiverWizard({installed: true, answers: ['cancel', 'agree']});
    assertNoImports(ui);
    assert.match(ui.nodes.page.innerHTML, /Recover older key/);
    await ui.click(action);
    assert.ok(!ui.calls.includes('Identity.' + action));
    await ui.click(action);
    assert.equal(ui.calls.at(-1), 'Identity.' + action);
    assert.equal(ui.prompts[1].includes('id="secret"'), action === 'legacy');
    assert.ok(!ui.nodes.page.innerHTML.includes(input));
    assert.equal(ui.now.package, null);
  });
}

test('a failed rebuild leaves no previous receiver ready for installation', async () => {
  const ui = await receiverWizard({buildErrors: [null, 'Build failed']});
  await ui.click('build');
  await ui.click('cancel');
  assert.ok(ui.now.package);
  await assert.rejects(ui.click('build'), /Build failed/);
  assert.equal(ui.now.step, 4);
  assert.equal(ui.now.review, null);
  assert.equal(ui.now.package, null);
  assert.match(ui.nodes.actions.innerHTML, /data-action="install"[^>]*disabled/);
});

test('a changed receiver digest cancels review before the user can install', async () => {
  const ui = await receiverWizard({reviewHash: 'b'.repeat(64)});
  await assert.rejects(ui.click('build'), /changed/i);
  assert.deepEqual(ui.calls.slice(-2), ['install', 'cancel']);
  assert.equal(ui.now.package, null);
  assert.equal(ui.now.review, null);
});

test('incomplete tool setup blocks a receiver build', async () => {
  const ui = await receiverWizard({tools: adb, answers: ['agree'], fullResult: adb});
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
