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
const now = {step:0,manage:false,target:'diagnostic',car:null,tools:{},package:null,phones:[],report:'',comparison:null,review:null};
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
  const items=[
    ['cable','Android Debug Bridge','ADB','Connects your computer to the car.'],
    ['shield','PowerShell 7','PowerShell','Compares the car with the T400 profile and runs source builds.']
  ];
  if(config.project.ready)items.push(['laptop','JDK 17','JavaHome'],['box','Android SDK 33','SDK']);
  return sheet(items.map(([symbol,name,field,hint])=>{
    const path=now.tools[field];
    const label=path?'Ready':path==null?'Checking…':field==='ADB'?'Missing':'Optional';
    return row(symbol,name,path?text(path):hint||'Used to build Hackura from source.','<span class="pill '+(path?'ok':'')+'">'+label+'</span>');
  }).join(''));
}
function choices(){
  const receiver=now.manage?'Manage the installed receiver':config.project.ready?'Build the included source':'Projection unavailable in this release';
  return '<div class="choices">'+[['diagnostic','display','Diagnostics','Included display, input and sound test'],['hackura','box','Hackura',receiver]].map(([value,symbol,name,desc])=>
    '<button aria-pressed="'+(now.target===value)+'" data-action="'+value+'">'+icon(symbol)+'<span>'+name+'<small>'+desc+'</small></span></button>').join('')+'</div>';
}
function showCar(){
  const c=now.car;
  if(!c)return note('Connect just the head unit and check it before making any changes.');
  if(!c.compatible)return note('<b>Mismatch</b> · '+text((c.issues||[]).join(' · '))+'<br>Installation is blocked. Restore your original USB mode when finished.','warn');
  return sheet(row('shield',text(c.model)+' · Android API '+text(c.api),'Hackura '+(c.hackura?'installed':'absent')+' · Diagnostics '+(c.diagnostic?'installed':'absent'),'<span class="pill ok">Match</span>'));
}
function clearReport(){
  now.report='';
  now.comparison=null;
}
function compatibilityReport(){
  const comparison=now.comparison;
  if(!now.report){
    const kind=now.tools.PowerShell?'a detailed T400 comparison':'a basic compatibility report';
    return note('Save '+kind+' on this computer while connected. The report excludes the ADB serial.');
  }
  const summary=note('Saved a private '+(comparison?'T400 comparison':'basic report')+'.<div class="path">'+text(now.report)+'</div>','ok');
  if(!comparison)return summary;
  const fields={
    'ro.product.brand':'Brand','ro.product.manufacturer':'Manufacturer','ro.product.device':'Device',
    'ro.build.version.release':'Android version','ro.build.version.sdk':'Android API',
    'ro.build.id':'Build ID','ro.build.version.incremental':'Build revision','ro.sf.lcd_density':'Display density',
    'screen':'Screen size','app com.honda.settings':'Factory settings app',
    'app com.honda.androidauto.projection.sink':'Factory Android Auto app'
  };
  return summary+'<details '+(comparison.match?'':'open')+'><summary>T400 profile · '+
    (comparison.match?'All checks match':'Differences found')+'</summary>'+
    '<table class="comparison"><caption>'+text(comparison.profile)+'</caption>'+
    '<thead><tr><th>Check</th><th>Your car</th><th>Tested value</th><th>Result</th></tr></thead><tbody>'+
    comparison.items.map(i=>'<tr><th scope="row">'+text(fields[i.item]||i.item)+'</th><td>'+text(i.car)+'</td><td>'+text(i.tested)+'</td>'+
      '<td>'+(i.ok?'Match':'<b class="warn">Mismatch</b>')+'</td></tr>').join('')+
    '</tbody></table></details>';
}
function canContinue(){
  return now.car?.compatible&&now.report&&(!now.comparison||now.comparison.match);
}
function packageInfo(pkg){
  return '<div class="note"><b>'+text(pkg.package)+'</b> · '+text(pkg.label)+'<div class="path">'+text(pkg.package==='org.rdxresearch.diagnostics'?'Included file · headunit-diagnostics-0.1.0.apk':pkg.path)+'<br>SHA-256 '+text(pkg.sha256)+'</div></div>';
}
function hasKey(){
  return config.keyMode==='passphrase'||config.keyMode==='system';
}
function needsOriginal(){
  return config.keyMode==='missing'||(now.car?.hackura&&!hasKey());
}
function signingStatus(){
  if(config.keyMode==='error')return 'The saved key is unreadable. Keep it safe and restore a backup in a fresh computer account.';
  if(needsOriginal())return 'An update requires your original key. Open Advanced to recover it.';
  if(!hasKey())return 'Hackura creates a local key on your first build. For updates, recover your original key under Advanced.';
  const protection=config.keyMode==='system'?'Protected by this computer':'Protected by a local passphrase';
  return protection+' · '+(config.unlocked?'Unlocked for this session':'Unlocks when needed');
}
function receiver(build=false){
  const p=config.project;
  const version=p.version?' · '+text(p.version):'';
  const source=row('folder','Receiver source'+version,p.source?'The public source ships with this installer. Hackura checks its files automatically.':'Hackura could not verify the bundled source. Reopen the app or get a fresh copy.',
    p.source?'<span class="pill ok">Included</span>':'<span class="pill warn">Unavailable</span>');
  const reports='<p>Local project and private reports</p><div class="path">'+text(config.root)+'</div>';
  if(!p.ready){
    const why=p.source?'This release lacks the vendor runtime and authorized projection data required for Android Auto.':'The receiver is disabled until Hackura can verify its files.';
    return sheet(source+row('shield','Projection unavailable',why+' You can still use Diagnostics to test the screen, input and sound.')+
      (p.source&&!now.manage?row('box','Optional source build','Check that the included code compiles. This won’t create an installable APK or change the car.',button('build','Build Hackura')):''))+
      '<details><summary>Advanced</summary>'+reports+(hasKey()?'<div class="hbox">'+button('backup','Back up key')+'</div>':'')+'</details>';
  }
  const keyActions=hasKey()?(build?'':button('backup','Back up key')):
    (config.keyMode==='error'?'':button('restore','Restore backup')+button('kit','Use tester kit key')+button('legacy','Recover older key'));
  const advanced='<details'+(needsOriginal()?' open':'')+'><summary>Advanced</summary>'+
    (keyActions?'<div class="hbox">'+keyActions+'</div>':'')+reports+'</details>';
  return sheet(source+row('shield','Signing key',signingStatus(),hasKey()&&build?button('backup','Back up key'):''))+
    (build?'<div class="hbox">'+button('build','Build Hackura',now.package?'':'primary',
      !now.car?.compatible||needsOriginal()||config.keyMode==='error')+'</div>':'')+advanced;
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
  return body+sheet(actions)+(diag?'':receiver())+detail();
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
        row('display','Trying it at home?',config.project.ready?'Verify Diagnostics without a car. The receiver source is included.':'Verify Diagnostics without a car. This release includes the receiver source, but Android Auto projection is unavailable.'));
      actions=button('try','Try Diagnostics','back')+next('Get started');
      break;
    case 1:{
      const t=now.tools, checks=t.ADB&&t.PowerShell;
      const complete=checks&&(!config.project.ready||(t.JavaHome&&t.SDK));
      const needsShell=config.nix&&(!checks||!t.JavaHome||!config.nixSDKAvailable);
      const setup=needsShell?button('nix','NixOS instructions '+icon('external')):
        checks?button('prepare','Prepare Hackura'):button('setup','Set up tools')+
          (!t.ADB&&!t.PowerShell?button('usb-only','Set up USB only','link'):'');
      const tip=complete?'Ready for connection checks and Diagnostics. You can continue to the vehicle.':
        needsShell?'Use the packaged NixOS app or the Nix development shell for missing tools.':
        !t.ADB?(t.PowerShell?'Set up the USB connection tools to continue.':'Set up USB and the detailed T400 report, or choose USB only for basic checks.'):
        !t.PowerShell?'USB is ready. Continue with a basic report or set up PowerShell for the detailed comparison.':
        'Ready for connection checks and Diagnostics. Choose Prepare Hackura to get the remaining build tools.';
      html=title('Prepare your computer','Get ready on Wi-Fi before going to the car. Hackura reuses tools already on this computer.')+tools()+
        note(tip,complete?'ok':'')+
        '<div class="hbox">'+button('doctor','Check tools')+(complete?'':setup)+'</div>'+receiver()+detail();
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
      html=title('Check compatibility',c?.compatible?'Confirm this is your head unit. Matching the reference profile cannot guarantee successful projection.':'You can save a report to help diagnose the mismatch.')+showCar()+
        '<div class="hbox">'+button('compat','Save report')+'</div>'+compatibilityReport()+detail();
      actions+=next('Continue','next',!canContinue());
      break;
    case 4:{
      const diag=now.target==='diagnostic';
      html=title('Choose an application',diag?'Verify the included test app before reviewing any changes.':config.project.ready?'Build, sign and verify the receiver on this computer before installation.':'Select Diagnostics to run the included display, input and sound tests.')+choices();
      if(diag){
        html+=note('Head Unit Diagnostics 0.1.0 checks display, input and sound. It does not provide Android Auto.')+
          '<div class="hbox">'+button('verify','Verify package')+'</div>';
      }else{
        html+=receiver(true);
        if(now.package)html+=note('Back up the signing key so you can update Hackura from another computer.','ok');
      }
      if(now.package)html+=packageInfo(now.package);
      html+=detail();
      actions+=next('Review install','install',!now.package);
      break;
    }
    case 5:
      html=title('Review installation','Check the model, app and full SHA-256. Cancel if you do not recognize this file, package or device.')+
        showCar()+packageInfo(now.review.apk)+(now.target==='hackura'?note('Keep an encrypted signing backup for updates. Use Manage → Advanced → Back up key after installation.'):'')+note(text(now.review.summary)+'<br>Approval expires in three minutes. A manufacturer warning may persist after removal.','warn');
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
  if(action==='check'||action==='compat'){
    now.car=null;
    clearReport();
  }
  const response=await bridge.Run({action,target:now.target,...extra});
  const r=response.result;
  if(r.tools)now.tools=r.tools;
  if(['check','compat','install'].includes(action))now.car=r.car||null;
  if(r.report)activity('Saved to '+r.report);
  if(r.apk)activity(r.apk.package+' · SHA-256 '+r.apk.sha256);
  // The backend reports profile mismatches as failures. Keep the read-only
  // report available while preventing progression to the application step.
  if(action==='compat'&&r.car&&r.report&&(!response.error||!r.car.compatible)){
    now.report=r.report;
    now.comparison=r.comparison||null;
  }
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
// The only download gate. Checking the bundled diagnostic never opens it.
// An explicit SDK decision covers just the selected tools, never a car action.
async function prepareTools(scope='adb'){
  const t=now.tools, full=scope==='full', wantPS=scope!=='adb';
  const needPS=wantPS&&!t.PowerShell, buildMissing=!t.JavaHome||!t.SDK;
  if(t.ADB&&!needPS&&(!full||!buildMissing))return true;
  if(config.nix&&(!t.ADB||needPS||!t.JavaHome||!config.nixSDKAvailable)){
    throw new Error('Open the packaged NixOS app or use the Nix development shell for missing tools.');
  }
  const optional=config.project.ready&&scope==='check'&&buildMissing;
  const items=[];
  if(!t.ADB)items.push('Android Platform-Tools (ADB) for USB connections');
  if(needPS)items.push('PowerShell 7 for the T400 report and source builds');
  if(full&&!t.JavaHome)items.push('Java Development Kit (JDK) 17');
  if(full&&!t.SDK)items.push('Android SDK 33 and Build-Tools 32.0.0');
  const sdkTerms=!t.ADB||((full||optional)&&!t.SDK);
  const body='<p>'+(config.nix?'Nix will prepare the pinned Android tools.':'Hackura will download missing tools to your user account and reuse them next time.')+'</p>'+
    '<ul class="downloads">'+items.map(item=>'<li>'+item+'</li>').join('')+'</ul>'+
    (scope==='check'&&needPS?'<p>'+(t.ADB?'Cancel to continue with a basic USB report.':'For a basic report, cancel and choose Set up USB only.')+'</p>':'')+
    (optional?'<label class="extraTools"><input type="checkbox" id="includeAPK"><span>Include Hackura build tools<small>Get missing JDK 17 and Android SDK tools to build the receiver. Skip this larger download for Diagnostics.</small></span></label>':'')+
    (sdkTerms?'<p>Android tool downloads require your agreement to the Android SDK license.</p>'+
      '<button id="terms" class="link">Read Android SDK terms '+icon('external')+'</button>':'');
  const choice=dialog('Prepare your computer',body,sdkTerms?'Agree & set up':'Set up tools');
  if(sdkTerms)$('terms').onclick=()=>bridge.Help('license');
  if(!await choice){
    message('Setup cancelled. No tools downloaded.','');
    return false;
  }
  const wantFull=full||(optional&&$('includeAPK').checked);
  const action=wantFull&&buildMissing?'setup':!needPS?'setup-adb':t.ADB?'setup-powershell':'setup-check';
  const review=await task(action);
  if(!review.ticket)throw new Error('Unable to review tool setup. Try again.');
  const result=await task('confirm',{ticket:review.ticket});
  if(!now.tools.ADB||(wantPS&&!now.tools.PowerShell)||(wantFull&&(!now.tools.JavaHome||!now.tools.SDK))){
    throw new Error('Some tools are still missing. Check your connection and retry setup.');
  }
  render();
  message(result.summary,'ok');
  return true;
}

// Passwords are confined to the current dialog and signing call. They never
// enter the activity trail, installer request, project settings or storage.
async function credentials(action){
  const [name,tip,accept]={
    save:['Protect your signing key','System key storage is unavailable. Choose a local passphrase of at least 12 characters. You’ll need it when you reopen Hackura.','Save key'],
    unlock:['Unlock your signing key','Enter the local passphrase for this computer.','Unlock'],
    backup:['Back up your signing key','Choose a separate passphrase of at least 12 characters. Save the encrypted .hackura-key file somewhere safe. You’ll need both to restore it.','Choose destination'],
    restore:['Restore your signing key','Enter the passphrase you used to encrypt your .hackura-key backup.','Choose backup'],
    legacy:['Recover your signing key','Use your original .p12 file. Enter its password and private key alias.','Choose key'],
    kit:['Use your tester kit key','Select the original owner-signing.p12 file. Hackura will also read owner-signing.pass beside it. Both stay on this computer.','Allow and choose key'],
  }[action];
  const confirm=action==='save'||action==='backup';
  const field=(id,label)=>'<label class="credential">'+label+'<input id="'+id+'" type="password" autocomplete="off" maxlength="4096" spellcheck="false"></label>';
  let fields=action==='kit'?'':field('secret',action==='legacy'?'Keystore password':'Passphrase');
  if(confirm)fields+=field('repeat','Repeat passphrase');
  if(action==='legacy')fields+='<label class="credential">Key alias<input id="alias" value="hackura-owner" maxlength="1024" autocomplete="off" spellcheck="false"></label>';
  let warning='';
  for(;;){
    const answer=dialog(name,'<p>'+tip+'</p>'+fields+warning,accept);
    $('secret')?.focus?.();
    const ok=await answer;
    const secret=$('secret')?.value||'', repeated=$('repeat')?.value, alias=$('alias')?.value||'';
    for(const id of ['secret','repeat','alias'])if($(id))$(id).value='';
    $('modal').innerHTML='';
    if(!ok)return null;
    if(confirm&&([...secret].length<12||secret!==repeated)){
      warning=note('Enter the same passphrase twice, using at least 12 characters.','warn');
    }else if(action!=='kit'&&(!secret||(action==='legacy'&&!alias.trim()))){
      warning=note('Fill in each field to continue.','warn');
    }else return action==='legacy'?[secret,alias,'']:['','',secret];
  }
}

async function identity(action){
  if(action==='backup'&&!config.unlocked&&!(await identity('prepare')))return false;
  let request=action;
  for(;;){
    const args=request==='prepare'?['','','']:await credentials(request);
    if(!args){
      if(request==='save'||request==='unlock')await bridge.Identity('cancel','','','');
      message('Signing action cancelled.','');
      return false;
    }
    message('Preparing your signing key…','busy');
    const result=await bridge.Identity(request,...args);
    args.fill('');
    if(result.need){request=result.need;continue}
    config=await bridge.Settings();
    render();
    if(result.error)throw new Error(result.error);
    if(result.cancelled){message('Signing action cancelled.','');return false}
    message(result.summary||'Signing key ready.','ok');
    return true;
  }
}

async function pending(action,extra){
  const r=await task(action,extra);
  if(!r.ticket)throw new Error('Unable to start a review.');
  const remove=action==='uninstall';
  const ok=await dialog('Review changes','<p>'+text(r.summary)+'</p>',remove?'Uninstall':'Rename',remove);
  if(ok){now.car=null;now.phones=[]}
  const applied=await task(ok?'confirm':'cancel',{ticket:r.ticket});
  render();
  message(applied.summary,ok?'ok':'');
}
async function showStep(step){
  const starting=now.step===0;
  now.manage=false;
  now.step=step;
  if(step<=2){now.car=null;clearReport()}
  if(step<=4)now.package=null;
  if(step===0){now.target='diagnostic';now.phones=[]}
  render();
  if(step===1){
    await task('doctor');
    render();
    if(starting&&!config.nix)await prepareTools('check');
  }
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
        now.step=2;clearReport();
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
    case 'next':
      if(now.step===3&&!canContinue())return;
      return showStep(now.step+1);
    case 'manage':
      now.manage=true;now.phones=[];now.car=null;now.step=0;now.target='hackura';clearReport();now.package=null;break;
    case 'try':{
      const r=await task('verify',{target:'diagnostic'});
      await dialog('Diagnostics verified','<p>The bundled display and sound test matches its published SHA-256. No device changes.</p>'+packageInfo(r.apk));return;
    }
    case 'hackura':case 'diagnostic':now.target=key;now.phones=[];now.package=null;break;
    case 'doctor':await task('doctor');break;
    case 'setup':return prepareTools('check');
    case 'usb-only':return prepareTools();
    case 'prepare':if(config.project.ready)return prepareTools('full');return;
    case 'connect':
      await task('doctor');
      if(!await prepareTools())return;
      try{await task('check')}
      catch(e){
        if(now.car&&!now.car.compatible)now.step=3;
        throw e;
      }
      return showStep(3);
    case 'check':
      now.phones=[];now.car=null;
      await task('doctor');
      render();
      if(!await prepareTools())return;
      await task('check');break;
    case 'compat':
      try{await task('compat')}
      catch(e){if(!now.car)now.step=2;throw e}
      break;
    case 'kit':case 'legacy':case 'restore':
      if(!config.project.ready)return;
      if(!now.tools.JavaHome){
        await task('doctor');
        if(!now.tools.JavaHome&&!await prepareTools('full'))return;
      }
      return identity(key);
    case 'backup':return identity(key);
    case 'build':case 'verify':{
      if(key==='build'&&!config.project.ready){
        if(!config.project.source||now.manage||!(now.step===1||(now.step===4&&now.target==='hackura')))return;
        const proceed=await dialog('Build the included source?',
          '<p>This optional check compiles Hackura on your computer. It may require a download for PowerShell, Java and the Android SDK.</p>'+
          note('The projection runtime is unavailable. This build cannot produce a working Android Auto APK or install anything on your head unit.','warn'),'Build source');
        if(!proceed)return;
        now.package=null;
        await task('doctor');
        if(!await prepareTools('full'))return;
        const checked=await task('compile',{target:'hackura'});
        render();message(checked.summary,'ok');return;
      }
      if(key==='build'&&(now.target!=='hackura'||!now.car?.compatible||needsOriginal()||config.keyMode==='error'))return;
      if(key==='verify'&&now.target!=='diagnostic')return;
      now.package=null;
      render();
      if(key==='build'){
        await task('doctor');
        if(!await prepareTools('full')||!await identity('prepare'))return;
      }
      const r=await task(key);
      now.package=r.apk;
      if(key==='build'&&now.package)return act('install');
      render();message(r.summary,'ok');return;
    }
    case 'install':{
      const previous=now.package;
      if(!previous)return;
      now.package=null;
      const r=await task('install');
      if(!r.ticket||!r.apk||previous.sha256!==r.apk.sha256){
        if(r.ticket)await task('cancel',{ticket:r.ticket});
        throw new Error(now.target==='hackura'?'The receiver changed. Choose Build Hackura again.':'The file changed. Verify the package again.');
      }
      now.package=previous;now.review=r;now.step=5;break;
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
    if(key==='install'&&!now.car?.compatible){now.step=2;clearReport()}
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
