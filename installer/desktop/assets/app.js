'use strict';

// All markup from the device, local paths, or user input goes through text().
// Only the packaged Wails bindings can perform operations.
const $ = id => document.getElementById(id);
const text = value => String(value ?? '').replaceAll('&','&amp;').replaceAll('<','&lt;').replaceAll('>','&gt;').replaceAll('"','&quot;');
const icon = name => '<svg class="i" aria-hidden="true"><use href="#'+name+'"/></svg>';
const button = (key,title,kind='',disabled=false) =>
  '<button data-action="'+key+'" class="'+kind+'" '+(disabled?'disabled':'')+'>'+title+'</button>';
const row = (symbol,title,detail,action='') =>
  '<div class="row"><div class="symbol">'+icon(symbol)+'</div><div class="grow"><h2>'+title+'</h2><p>'+detail+'</p></div>'+action+'</div>';
const sheet = content => '<div class="sheet">'+content+'</div>';
const note = (msg,kind='') => '<div class="note '+kind+'">'+msg+'</div>';
const stepNames = ['Welcome','Computer','Connect','Compatibility','Application','Review','Finish'];
const next = (label='Continue',key='next',disabled=false) => button(key,label+' '+icon('arrow'),'primary',disabled);
const back = () => button('back','Back','back');
const now = {step:0,manage:false,target:'diagnostic',car:null,tools:{},package:null,phones:[],report:'',path:'',review:null};
let bridge, config, busy=false;
const trail = [];
function activity(line){
  if(!line)return;
  trail.push(line);
  if(trail.length>80)trail.shift();
  if($('trail'))$('trail').textContent=trail.join('\n');
}
function message(line='',kind='warn'){
  $('feedback').className=kind;
  $('feedback').textContent=line;
  $('feedback').hidden=!line;
}
function detail(){
  return '<details><summary>Session activity</summary><div class="path" id="trail">'+text(trail.join('\n'))+'</div></details>';
}
function title(name,desc) {
  return '<div class="overline">'+(now.manage?'Head unit':'Step '+(now.step+1)+' of 7')+'</div><h1 tabindex="-1">'+name+'</h1><p class="intro">'+desc+'</p>';
}
function tools(){
  return sheet([['laptop','JDK 17','JavaHome'],['box','Android SDK 33','SDK'],['cable','Android Debug Bridge','ADB']].map(([symbol,name,field])=>{
    const path=now.tools[field];
    const label=path?'Ready':path==null?'Not checked':'Missing';
    return row(symbol,name,path?text(path):field==='ADB'?'Required for the USB connection.':'Required for private builds and packages.','<span class="pill '+(path?'ok':'')+'">'+label+'</span>');
  }).join(''));
}
function choices(){
  return '<div class="choices">'+[['diagnostic','display','Diagnostics','Included display, input and sound test'],['hackura','box','Hackura','Your signed APK or prepared project']].map(([value,symbol,name,desc])=>
    '<button aria-pressed="'+(now.target===value)+'" data-action="'+value+'">'+icon(symbol)+'<span>'+name+'<small>'+desc+'</small></span></button>').join('')+'</div>';
}
function showCar(){
  const c=now.car;
  if(!c)return note('Connect just the head unit and check it before making any changes.');
  if(!c.compatible)return note('<b>Mismatch</b> · '+text((c.issues||[]).join(' · '))+'<br>Stop and restore your original USB mode.','warn');
  return sheet(row('shield',text(c.model)+' · Android API '+c.api,'Hackura '+(c.hackura?'installed':'absent')+' · Diagnostics '+(c.diagnostic?'installed':'absent'),'<span class="pill ok">Match</span>'));
}
function packageInfo(pkg){
  return '<div class="note"><b>'+text(pkg.package)+'</b> · '+text(pkg.label)+'<div class="path">'+text(pkg.package==='org.rdxresearch.diagnostics'?'Included file · headunit-diagnostics-0.1.0.apk':pkg.path)+'<br>SHA-256 '+text(pkg.sha256)+'</div></div>';
}
function folder(){
  return '<details><summary>Project and report folder</summary><p>Only choose a project you trust. It can supply executable tools. Private reports are saved under this folder.</p><div class="path">'+text(config.root)+'</div><div class="hbox">'+button('project','Choose folder')+button('default','Use default')+'</div></details>';
}
function manage(){
  const diag=now.target==='diagnostic';
  const usable=now.car?.compatible && now.car[now.target];
  let body=title('Manage your head unit','Park, disconnect your phone and connect one authorized head unit in ADB mode.')+choices()+showCar();
  let actions=row('cable','Connection','Refresh the model and installed apps.',button('check','Check unit'));
  if(!diag){
    actions+=row('phone','Saved phones','Add and select your main phone on the head unit.',button('devices','Load phones','',!usable));
    if(now.phones.length){
      actions+='<div class="row"><select aria-label="Saved phone" id="phone">'+now.phones.map(p=>'<option value="'+text(p.id)+'">'+text(p.name||p.id)+(p.main?' · Main':'')+'</option>').join('')+'</select><input id="nickname" aria-label="New nickname" maxlength="30" placeholder="New nickname">'+button('rename','Rename')+'</div>';
    }
    actions+=row('folder','Saved reports','Save logs in Hackura first. Keep the copied files private.',button('logs','Copy logs','',!usable));
  }
  actions+=row('box','Remove '+(diag?'Diagnostics':'Hackura'),(diag?'':'Disable wireless projection and restore settings first. ')+'This deletes the app and its data.',button('uninstall','Uninstall','danger',!usable));
  return body+sheet(actions)+folder()+detail();
}

function render(){
  const c=now.car;
  $('status').textContent=!c?'No unit checked':c.compatible?'Profile match':'Profile mismatch';
  $('status').className='pill'+(!c?'':c.compatible?' ok':' warn');
  $('steps').innerHTML=stepNames.map((name,i)=>{
    const current=i===now.step&&!now.manage, done=i<now.step;
    return '<button '+(current?'aria-current="step" ':'')+'data-action="step'+i+'" class="'+(current?'active':done?'done':'')+'" '+(now.step===6||i>now.step?'disabled':'')+'><span class="num">'+(done?icon('check'):i+1)+'</span>'+name+'</button>';
  }).join('');
  $('manageTab').className=now.manage?'active':'';
  let html='', actions=back();
  if(now.manage){
    html=manage();
    actions=button('welcome','Return to setup','back');
  }else switch(now.step){
    case 0:
      html=title('Set up your head unit','Check your computer and vehicle, then review the app before installing.')+
        '<img class="hero" alt="Illustration of a widescreen dashboard with a navigation route" src="road.svg">'+
        sheet(row('cable','For a vehicle installation','Park safely and have a USB data cable ready. Use only a head unit you own or have permission to test.')+
        row('display','Trying it at home?','Verify the included Diagnostics app without a car. Android Auto requires your own trusted Hackura package.'));
      actions=button('try','Try Diagnostics','back')+next('Get started');
      break;
    case 1:{
      const t=now.tools, missing=!t.JavaHome||!t.SDK||!t.ADB;
      html=title('Prepare your computer','We’ll check for the tools the installer can use. Set them up on Wi-Fi before going to the car.')+tools()+
        (missing?note(config.nix?'Launch Hackura inside the project’s Nix shell for missing Java or Android tools.':'Set up missing tools in your user account. You can continue with ADB alone for the included Diagnostics app.') :note('All three tools are ready. You can continue to the vehicle.','ok'))+
        '<div class="hbox">'+button('doctor','Check tools')+(missing?(config.nix?button('nix','NixOS instructions '+icon('external')):button('setup','Set up tools')):'')+'</div>'+folder()+detail();
      actions+=next('Continue','next',!t.ADB);
      break;
    }
    case 2:
      html=title('Connect the head unit','Keep the vehicle parked with stable power. Never idle in an enclosed space.')+
        sheet(row('phone','Disconnect your phone','Unplug other Android devices and close any emulators on this computer.')+
        row('manage','Switch the data port to ADB','Record the original USB mode first. Return to Home after switching.',button('usb','USB guide '+icon('external'),'link'))+
        row('cable','Connect the USB data cable','Use the projection data port. Choose Check connection and approve only your computer’s debugging request. Repeat the check after authorizing.'))+
        (c?showCar():'')+detail();
      actions+=next('Check connection','connect');
      break;
    case 3:
      html=title('Check compatibility','Confirm this is your head unit. A match checks the reference profile and cannot guarantee successful projection.')+showCar()+
        (now.report?note('Saved a private compatibility report.<div class="path">'+text(now.report)+'</div>','ok'):note('Save a compatibility report on this computer before continuing. The report excludes the ADB serial.'))+
        '<div class="hbox">'+button('compat','Save report')+'</div>'+detail();
      actions+=next('Continue','next',!c?.compatible||!now.report);
      break;
    case 4:{
      const diag=now.target==='diagnostic';
      html=title('Choose an application','Verify the package on this computer before reviewing any changes.')+choices();
      if(diag)html+=note('Head Unit Diagnostics 0.1.0 checks display, input and sound. It does not provide Android Auto.');
      else html+=sheet(row('box','Signed receiver package',text(now.path||'Select a trusted Hackura APK from your computer.'),button('apk','Choose APK'))) +
        '<details><summary>Build from source</summary><p>Select a trusted, prepared owner project. Set HACKURA_SIGNING_PASSWORD privately before starting the installer. Keep your original signing key for updates.</p><div class="path">'+text(config.root)+'</div><div class="hbox">'+button('project','Choose folder')+button('build','Build from source','',config.root===config.home)+'</div></details>';
      html+='<div class="hbox">'+button('verify','Verify package','',!diag&&!now.path)+'</div>';
      if(now.package)html+=packageInfo(now.package);
      html+=detail();
      actions+=next('Review install','install',!now.package);
      break;
    }
    case 5:
      html=title('Review installation','Check the model, app and full SHA-256. Cancel if you do not recognize this file, package or device.')+
        showCar()+packageInfo(now.review.apk)+note(text(now.review.summary)+'<br>Approval expires in three minutes. A manufacturer warning may persist after removal.','warn');
      actions=button('cancel','Cancel','back')+button('confirm','Install','primary');
      break;
    case 6:
      html=title('Package installed','Android confirmed the package is present. Check the version on the unit after an update.')+
        sheet(row('cable','Restore the original USB mode','Disconnect the laptop. Restore the recorded setting, usually CARPLAY, and return to Home.')+
        (now.target==='diagnostic'?row('display','Run Head Unit Diagnostics','Open the app and test the screen, touchpad and sound while parked.'):row('phone','Set up your Android phone','Follow your build’s manual permission and startup instructions, then select your main phone in Hackura.'))+
        row('shield','Check normal operation','Verify factory controls and sound. If a manufacturer warning appears, avoid Remove all.'))+detail();
      actions=button('manage','Manage','back')+button('welcome','Finish','primary');
  }
  $('page').innerHTML=html;
  $('actions').innerHTML=actions;
  $('scroll').scrollTop=0;
}

async function task(action,extra={}){
  message('Working…','busy');
  const response=await bridge.Run({action,target:now.target,...extra});
  const r=response.result;
  if(r.tools)now.tools=r.tools;
  if(['check','compat','install'].includes(action))now.car=r.car||null;
  if(r.report)activity('Saved to '+r.report);
  if(r.apk)activity(r.apk.package+' · SHA-256 '+r.apk.sha256);
  if(response.error)throw new Error(response.error);
  activity(r.summary);
  message();
  return r;
}

// Confirmation tickets stay in memory for one review. No action can complete
// from just opening a page, navigating back, or selecting a different target.
function dialog(name,body,accept='',danger=false){
  const el=$('modal');
  el.innerHTML='<h2 id="dialogTitle">'+name+'</h2>'+body+
    '<div class="hbox"><button id="decline" autofocus>'+(accept?'Cancel':'Close')+'</button>'+
    (accept?'<button id="agree" class="'+(danger?'danger':'primary')+'">'+accept+'</button>':'')+'</div>';
  return new Promise(resolve=>{
    el.returnValue='';
    el.onclose=()=>resolve(el.returnValue==='yes');
    $('decline').onclick=()=>el.close('no');
    if(accept)$('agree').onclick=()=>el.close('yes');
    el.showModal();
  });
}
async function pending(action,extra){
  const r=await task(action,extra);
  if(!r.ticket)throw new Error('Unable to start a review.');
  const setup=action==='setup',remove=action==='uninstall';
  const explanation=setup?'<p>Download any missing JDK 17 and Android tools to this computer’s user cache. Android setup accepts the SDK license. Continue only if you agree.</p><div class="hbox"><button id="terms" class="link">Read Android SDK terms '+icon('external')+'</button></div>':'<p>'+text(r.summary)+'</p>';
  const choice=dialog(setup?'Set up tools':'Review changes',explanation,setup?'Agree & set up':remove?'Uninstall':'Rename',remove);
  if(setup)$('terms').onclick=()=>bridge.Help('license');
  const ok=await choice;
  if(ok&&!setup){now.car=null;now.phones=[]}
  const applied=await task(ok?'confirm':'cancel',{ticket:r.ticket});
  render();
  message(applied.summary,ok?'ok':'');
}
async function showStep(step){
  now.manage=false;
  now.step=step;
  if(step<=2){now.car=null;now.report=''}
  if(step<=4)now.package=null;
  if(step===0){now.target='diagnostic';now.phones=[]}
  render();
  if(step===1){await task('doctor');render()}
}

async function act(key){
  if(['help','usb','nix'].includes(key))return bridge.Help(key);
  if(now.review){
    const ticket=now.review.ticket;
    now.review=null;
    now.step=4;
    if(key==='confirm'){
      now.car=null;
      try{
        const r=await task('confirm',{ticket});
        now.step=6;
        render();
        message(r.summary,'ok');
      }catch(err){
        now.step=2;now.report='';
        throw new Error(err.message+' Check the head unit again before retrying.');
      }
      return;
    }
    await task('cancel',{ticket});
    if(key==='cancel'||key==='step5'){render();message('Cancelled before applying changes.','');return}
  }
  if(key.startsWith('step'))return showStep(Number(key.slice(4)));
  switch(key){
    case 'welcome':return showStep(0);
    case 'back':return showStep(now.step-1);
    case 'next':return showStep(now.step+1);
    case 'manage':
      now.manage=true;now.phones=[];now.car=null;now.step=0;now.target='hackura';now.report='';now.package=null;break;
    case 'try':{
      const r=await task('verify',{target:'diagnostic'});
      await dialog('Diagnostics verified','<p>The bundled display and sound test matches its published SHA-256. No device changes.</p>'+packageInfo(r.apk));return;
    }
    case 'hackura':case 'diagnostic':now.target=key;now.phones=[];now.package=null;break;
    case 'doctor':await task('doctor');break;
    case 'setup':return pending('setup');
    case 'connect':
      await task('check');return showStep(3);
    case 'check':
      now.phones=[];await task('check');break;
    case 'compat':
      now.report='';
      try{now.report=(await task('compat')).report}
      catch(e){now.step=2;throw e}
      break;
    case 'apk': case 'project': case 'default':{
      const path=await bridge.Choose(key);
      if(!path)return;
      now.package=null;
      if(key==='apk')now.path=path;
      else{
        config.root=path;now.path='';now.phones=[];
        if(now.manage)now.car=null;
        await task('doctor');
      }
      break;
    }
    case 'build':case 'verify':{
      now.package=null;
      if(key==='build')now.path='';
      const r=await task(key);
      now.package=r.apk;
      if(key==='build')now.path=r.apk.path;
      render();message(r.summary,'ok');return;
    }
    case 'install':{
      const previous=now.package;
      const r=await task('install');
      if(!r.ticket||previous.sha256!==r.apk.sha256){
        if(r.ticket)await task('cancel',{ticket:r.ticket});
        now.package=null;
        throw new Error('The file changed. Verify the package again.');
      }
      now.review=r;now.step=5;break;
    }
    case 'devices':
      now.phones=(await task('devices')).phones||[];
      if(!now.phones.length)message('No saved phones. Add a phone on the head unit first.','');
      break;
    case 'rename':return pending('rename',{id:$('phone').value,name:$('nickname').value.trim()});
    case 'uninstall':return pending('uninstall');
    case 'logs':{
      const r=await task('logs');
      render();message(r.summary+'\n'+r.report,'ok');return;
    }
  }
  render();
}

document.addEventListener('click',async event=>{
  const key=event.target.closest('button[data-action]')?.dataset.action;
  if(!key||busy||!bridge)return;
  busy=true;
  document.querySelector('main').inert=document.querySelector('aside').inert=true;
  message();
  try{await act(key)}
  catch(error){
    const line=error.message||String(error);
    activity(line);
    if(key==='install'&&!now.car?.compatible){now.step=2;now.report=''}
    render();
    message(line);
  }finally{
    document.querySelector('main').inert=document.querySelector('aside').inert=false;
    busy=false;
  }
});

async function start(){
  try{
    bridge=window.go.main.Installer;
    window.runtime.EventsOn('progress',line=>{activity(line);if(busy)message(line,'busy')});
    config=await bridge.Settings();
    $('version').textContent='v'+config.version;
    render();
  }catch(error){message('Desktop controls could not start. Close and reopen Hackura. '+String(error))}
}
window.addEventListener('load',start);
