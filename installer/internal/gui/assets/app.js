'use strict';
const $ = id => document.getElementById(id);
const token = location.hash.slice(1) || sessionStorage.getItem('session');
history.replaceState(null,'','/');
if (token) sessionStorage.setItem('session',token);
let target = 'hackura', manage = false, busy = false;
const defaults = {
  hackura: 'Select your signed APK or use a prepared project.',
  diagnostic: 'The included diagnostic app tests display, input and sound.'
};

function activity(line, kind='') {
  const row = document.createElement('div');
  row.className = 'entry ' + kind;
  const stamp = document.createElement('time');
  stamp.textContent = new Date().toTimeString().slice(0,8);
  row.append(stamp,document.createTextNode(line));
  $('history').append(row);
  $('history').scrollTop = $('history').scrollHeight;
}
function feedback(line,kind='') {
  $('feedback').textContent = line;
  $('feedback').className = kind;
  $('feedback').hidden = !line;
}
function disable(on) {
  busy = on;
  for (const el of document.querySelectorAll('main button, main input, main select, header button')) el.disabled = on;
}
async function post(path,payload={}) {
  const r = await fetch(path, {
    method:'POST', headers:{'Content-Type':'application/json','X-Hackura-Session':token||''},
    body:JSON.stringify(payload)
  });
  if(!r.ok) throw new Error(r.status===403 ? 'Open the private link printed by this installer.' : 'Could not complete this request.');
  return r;
}
async function run(payload) {
  const response = await post('/run',payload);
  const reader = response.body.pipeThrough(new TextDecoderStream()).getReader();
  let buffer='';
  for (;;) {
    const {value,done} = await reader.read();
    if(done) throw new Error('The installer stopped before confirming the result. Check the head unit again.');
    buffer+=value;
    const lines=buffer.split('\n');
    buffer=lines.pop();
    for(const line of lines) {
      const event=JSON.parse(line);
      if (event.result) return event;
      if(event.log) activity(event.log);
    }
  }
}
function done(step,yes) {
  $('n'+step).classList.toggle('ok',yes);
  $('n'+step).textContent = yes?'✓':step;
}
function resetPackage() {
  done(3,false);
  $('pkgHint').textContent = defaults[target];
  $('pkgHint').className = '';
}
function showView() {
  const diag=target==='diagnostic';
  const name=diag?'Diagnostics':'Hackura';
  $('title').textContent = (manage?'Manage ':'Install ')+name;
  $('removeTitle').textContent = 'Remove '+name;
  $('removeHelp').textContent=diag?'Remove the diagnostic app and its data.':'Turn wireless projection off and restore settings before removing the app and its data.';
  $('subtitle').textContent = manage?'Check the connected unit and manage the installed app.':
    diag?'Check the display, controls and audio with the public test app.':'Use a trusted local build for your own head unit.';
  $('phoneSection').hidden=$('logsSection').hidden=diag;
  $('installPanel').hidden=manage;
  $('managePanel').hidden=!manage;
  for (const app of ['hackura','diagnostic']) $(app).setAttribute('aria-pressed',app===target);
  $('installTab').setAttribute('aria-pressed',!manage);
  $('manageTab').setAttribute('aria-pressed',manage);
  feedback('');
}
function showUnit(c) {
  done(2,!!c?.compatible);
  $('status').className=c?(c.compatible?'ok':'warn'):'';
  $('status').textContent = !c?'Not checked':c.compatible?'Match':'Mismatch';
  $('model').textContent = c?c.model:'Waiting for a check';
  $('detail').textContent = c ? (c.compatible?'Android API '+c.api+' · Hackura '+(c.hackura?'installed':'absent')+' · Diagnostics '+(c.diagnostic?'installed':'absent'):c.issues.join(' · ')) :
    'Only connect the head unit. Leave your phone unplugged.';
}
function render(r,action) {
  if (r.tools) {
    const t=r.tools;
    for (const [id,path] of [['java',t.JavaHome],['sdk',t.SDK],['adb',t.ADB],['powershell',t.PowerShell]]) {
      $(id).title=path||'Missing';
      $(id).className=path?'ok':'warn';
    }
    $('setupLine').hidden=!!(t.JavaHome&&t.SDK&&t.ADB&&t.PowerShell);
    done(1,$('setupLine').hidden);
  }
  if (r.defaultAPK) {
    $('apk').placeholder=r.defaultAPK;
    $('apk').title=$('apk').value||r.defaultAPK;
  }
  if (r.car) showUnit(r.car);
  if (r.apk) {
    const a=r.apk;
    $('apk').value=$('apk').title=a.path;
    done(3,true);
    $('pkgHint').textContent='Verified · '+a.label+' · SHA-256 '+a.sha256.slice(0,16)+'…';
    $('pkgHint').className='good';
    activity(a.package+' · SHA-256 '+a.sha256);
  }
  if (r.comparison) {
    activity('T400 profile • '+r.comparison.mismatches+' differences');
    for(const f of r.comparison.items) if(!f.ok) activity(f.item+' — observed '+f.car+', expected '+f.tested);
  }
  if (r.report) activity('Saved to '+r.report);
  if(action==='devices'){
    $('phone').replaceChildren();
    for (const p of r.phones||[]) $('phone').add(new Option((p.name||p.id)+(p.main?' · Main':''),p.id));
    $('renameLine').hidden=!r.phones?.length;
  }
}
function confirmChange(r,action) {
  return new Promise(resolve=>{
    const setup=action==='setup';
    $('confirmHeading').textContent=setup?'Set up development tools':'Review changes';
    $('message').textContent=r.summary;
    $('license').hidden=!setup;
    $('metadata').hidden=!r.apk;
    if(r.apk) $('metadata').textContent=r.apk.package+'\n'+r.apk.path+'\nSHA-256 '+r.apk.sha256;
    $('confirm').textContent=setup?'Agree & set up':action==='uninstall'?'Uninstall':action==='rename'?'Rename':'Install';
    const dialog=$('prompt');
    dialog.returnValue='';
    dialog.onclose=()=>resolve(dialog.returnValue==='yes');
    $('confirm').onclick=()=>dialog.close('yes');
    $('cancel').onclick=()=>dialog.close('no');
    dialog.showModal();
    $('cancel').focus();
  });
}
async function act(action) {
  if(busy)return;
  disable(true);
  feedback(action==='doctor'?'':'Working…');
  try{
    const fresh=action==='build'||action==='auto';
    if(fresh||action==='verify'||action==='install') resetPackage();
    if(fresh) $('apk').value='';
    if(action==='compat'||action==='check'||action==='auto') showUnit(null);
    let ev=await run({action,root:$('root').value.trim(),target,
      apk:fresh?'':$('apk').value.trim(),id:$('phone').value,name:$('name').value});
    render(ev.result,action);
    if(ev.error) {
      if(fresh) {
        $('pkgHint').textContent='Build stopped. Choose a known good APK or correct the problem and rebuild.';
        $('pkgHint').className='bad';
      }
      throw new Error(ev.error);
    }
    let cancelled=false;
    if (ev.result.ticket) {
      cancelled=!(await confirmChange(ev.result,action));
      feedback(cancelled?'Cancelling…':'Working…');
      ev=await run({action:cancelled?'cancel':'confirm',ticket:ev.result.ticket});
      if(!cancelled && action!=='setup') {
        showUnit(null);
        $('renameLine').hidden=true;
      }
      if(ev.error) throw new Error(ev.error);
      render(ev.result,'confirm');
    }
    activity(ev.result.summary,cancelled||action==='doctor'?'':'good');
    feedback(action==='doctor'?'':ev.result.summary,cancelled?'':'good');
  } catch(e) {
    const text=e instanceof TypeError?'Session disconnected. Reopen the installer and check status before retrying.':e.message;
    activity(text,'bad');
    feedback(text,'bad');
  } finally {disable(false)}
}
for(const b of document.querySelectorAll('[data-run]')) b.onclick=()=>act(b.dataset.run);
for(const name of ['hackura','diagnostic']) $(name).onclick=()=>{
  if(target===name)return;
  target=name; $('apk').value=''; resetPackage(); showView(); act('doctor');
};
$('manageTab').onclick=()=>{manage=true;showView()};
$('installTab').onclick=()=>{manage=false;showView()};
$('clear').onclick=()=>{$('history').replaceChildren();feedback('')};
$('help').onclick=()=>$('guide').showModal();
$('gotIt').onclick=()=>$('guide').close();
$('root').oninput=()=>{
  $('apk').value=''; $('apk').placeholder=''; $('apk').title='';
  $('renameLine').hidden=true;
  for(const id of ['java','sdk','adb']) {$(id).className='';$(id).title='Check tools again'}
  resetPackage();done(1,false);showUnit(null);feedback('Refresh to check this project folder.');
};
$('apk').oninput=()=>{resetPackage();feedback('')};
$('quit').onclick=async()=>{
  disable(true);
  try{await post('/quit')}catch{
    feedback('Quit could not be confirmed. Stop the installer in its terminal.','bad');
    disable(false);
    return;
  }
  sessionStorage.removeItem('session');
  document.querySelector('main').replaceChildren();
  const h=document.createElement('h1');
  h.textContent='Session closed';
  h.className='intro';
  document.querySelector('main').append(h,'You can close this tab.');
};
async function start(){
  disable(true);
  try {
    const c=await (await post('/start')).json();
    target=c.target;
    $('root').value=c.root;
    $('apk').value=c.apk;
    $('version').textContent='Hackura Installer  v'+c.version;
    showView();resetPackage();
    activity('Local session started.');
    disable(false);
    await act('doctor');
  }catch(e){feedback(e.message,'bad')}
}
start();
