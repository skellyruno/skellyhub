/* Skelly Hub 0.12 — customer-facing interface; all installs and licensing are server-side. */
'use strict';
const $ = selector => document.querySelector(selector);
const state = {
  csrf:'', sharedActivationBusy:false, sharedEnabled:false, sharedStatus:null, sharedLibrary:null, sharedCheckedAt:0, freeCatalog:null, freeCheckedAt:0, updateNotifications:false, updateAttemptAt:0, updateNoticeKey:'', updateChecking:false, products:[], installed:{}, favorites:[], account:null, email:'', apiURL:'',
  signedIn:false, source:'offline', reason:'', page:'home', filter:'all', query:'', sort:'curated',
  job:null, pollTimer:null, pollingErrors:0, version:'—', releaseTrust:'unknown', artworks:{}, lowPower:false, uiScale:85, vst3Path:'', installLocation:'system', activity:[], refreshing:false, welcomeSeen:false, showWelcome:false, welcomeMode:'intro', welcomeReturnPage:'home', startupWarning:''
};
const descriptions = {
  'skellytune-mini':'Pitch correction designed around musical transitions and expressive vocals.',
  'skelly-deesser':'Phrase-aware sibilance control that keeps natural vocal character.',
  'skelly-eq':'Precise tone shaping with a focused, compact equalizer.',
  'skelly-master':'Mastering tone, dynamics, clarity and finishing control.',
  'checkmate':'Chess-inspired performance, custom samples and move-to-MIDI editing.',
  'scratchpad':'Draw playback-speed curves for reverse, scratch and freeze effects.',
  'stopdial':'Tape-stop and time-stop effects for creative transitions.',
  'skell-separator':'Vocal and stem-separation research for music production.',
  'skell-spectre':'Spectral harmonics and tone enhancement.',
  'skell-fan':'Modulation, motion and evolving texture.',
  'skellymotion':'Make lyric videos with timing, effects and export tools.',
  'flp-modifier':'Inspect and modify FL Studio projects without opening the DAW.',
  'flp-cleaner':'Find missing and unused FL Studio audio references.',
  'skell-adliblab':'Create, process and arrange vocal ad-libs.',
  'skell-necromancer':'Revive dull audio with tone and harmonic processing.',
  'skell-silence':'Creative silence detection and cleanup.',
  'skell-glitch':'Rhythmic glitches and audio transformations.',
  'skell-preset':'Skelly vocal chains and creative processing in one plugin.',
  'skell-flang':'Modulation movement with layered flanging effects.',
  'skell-spacer':'Spatial movement, orbit and stereo effects.'
};
const glyphs = {'skellytune-mini':'♫','skelly-deesser':'〰','skelly-eq':'≋','skelly-master':'◇',
  'checkmate':'♞','scratchpad':'⌁','stopdial':'◴','skell-separator':'⇄','skell-spectre':'✧',
  'skell-fan':'✳','skellymotion':'▶','flp-modifier':'⌘','flp-cleaner':'⌁'};
const pageNames = {home:'HOME',discover:'DISCOVER',installed:'MY PLUGINS',licenses:'LICENSES',help:'HELP CENTER',settings:'SETTINGS'};
const categories = {plugin:'Audio plugin',app:'Desktop app',tool:'Creative tool'};
const escapeHTML = input => String(input??'').replace(/[&<>"']/g,c=>({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]));
const safeRepo = url => typeof url==='string' && /^https:\/\/github\.com\/skellyruno\/[A-Za-z0-9_.-]+\/?$/.test(url) ? url : '';
const product = slug => state.products.find(p=>p.slug===slug);
const tinyDate = d => { const t=Date.parse(d||''); return Number.isFinite(t)?new Date(t).toLocaleString():'Just now' };
function setPowerMode(){ document.documentElement.classList.toggle('eco-mode',state.lowPower); }
function applyUIScale(){
 document.body.classList.toggle('compact-ui',state.uiScale===85);
 document.documentElement.dataset.uiScale=String(state.uiScale);
}
// One-time first-run welcome. A returning user can opt in to show it on every launch.
// This screen is intentionally a lightweight static layer, not a continuously animated splash.
function welcomeVisible(){return !$('#welcome-screen').hidden}
function renderWelcome(){
 const content=$('#welcome-card-content');
 const intro=state.welcomeMode==='intro', login=state.welcomeMode==='login';
 const heading=intro?'Your plugin universe':login?'Welcome back.':'Join the universe.';
 const subtitle=intro?'All your sounds, tools and ideas. One place to discover, install and create.':login?'Sign in to access licenses, trials and your plugin library.':'One account for the Skelly products you own.';
 const noServer=!state.apiURL;
 content.innerHTML=`<h1>SKELLY<span>HUB</span></h1><p class="welcome-tagline">${heading}</p><p class="welcome-description">${subtitle}</p>
 ${intro?`<div class="welcome-buttons"><button class="welcome-primary" data-welcome="signin" id="welcome-primary">${state.signedIn?'My account':'Sign in'} <span>→</span></button><button class="welcome-secondary" data-welcome="continue">${state.signedIn?'Enter SkellyHub':'Continue offline'} <span>↗</span></button><button class="welcome-settings-btn" data-welcome="settings">⚙ &nbsp; Settings</button></div><p class="welcome-footnote">${state.signedIn?'You are already signed in. Your account stays connected.':'No account needed to explore the preview library.'}</p>`:
 noServer?`<div class="welcome-inline-note">Account sign-in needs a configured Skelly license server. The preview catalog still works without one.</div><div class="welcome-buttons"><button class="welcome-primary" data-welcome="settings">Configure server →</button><button class="welcome-secondary" data-welcome="back">← Back to welcome</button></div>`:
 `<form id="welcome-auth-form" data-mode="${login?'login':'register'}" class="welcome-auth-form"><label class="field-label" for="welcome-auth-email">EMAIL</label><input id="welcome-auth-email" class="input" type="email" name="email" autocomplete="username" placeholder="you@example.com" value="${escapeHTML(state.email)}" required><label class="field-label" for="welcome-auth-password">${login?'PASSWORD':'PASSWORD · AT LEAST 12 CHARACTERS'}</label><input id="welcome-auth-password" class="input" type="password" name="password" ${login?'':'minlength="12"'} autocomplete="${login?'current-password':'new-password'}" required><button class="welcome-primary" type="submit">${login?'Sign in':'Create account'} <span>→</span></button><p class="welcome-form-feedback" id="welcome-form-feedback" role="status" aria-live="polite"></p></form><div class="welcome-auth-links"><button data-welcome="${login?'register':'signin'}">${login?'Create an account':'Already have an account?'}</button><button data-welcome="back">← Back</button></div>`}
 `;
 $('#welcome-connection').textContent=state.source==='live'?'RELEASES CONNECTED':'PREVIEW CATALOG';
 document.querySelectorAll('.welcome-status-dot,.welcome-bottom-led').forEach(el=>el.classList.toggle('online',state.source==='live'));
}
function openWelcome(mode='intro'){
 if(!welcomeVisible())state.welcomeReturnPage=state.page;
 state.welcomeMode=mode;
 $('#welcome-screen').hidden=false;
 document.body.classList.add('welcome-open');
 $('.app-shell').inert=true;
 $('.app-shell').setAttribute('aria-hidden','true');
 renderWelcome();
 ($('#welcome-primary')||$('#welcome-auth-email')||$('#welcome-card-content .welcome-primary')||$('.welcome-card')).focus();
}
async function enterHub(page='home'){
 $('#welcome-screen').hidden=true;
 document.body.classList.remove('welcome-open');
 $('.app-shell').inert=false;
 $('.app-shell').removeAttribute('aria-hidden');
 state.welcomeSeen=true;
 setPage(page);
 // Don't block the user from entering Hub if saving a local preference fails.
 try{await api('/api/preferences','POST',{welcome_seen:true})}
 catch(err){toast('Welcome preference could not be saved: '+err.message,true)}
}
function welcomeAction(action){
 if(action==='continue'){enterHub(state.welcomeReturnPage);return}
 if(action==='settings'){enterHub('settings');return}
 if(action==='back'){openWelcome('intro');return}
 if(state.sharedEnabled&&(action==='signin'||action==='register')){enterHub('licenses');return}
 if(action==='signin'&&state.signedIn){enterHub('licenses');return}
 if(action==='signin'||action==='register'){openWelcome(action==='signin'?'login':'register')}
}
let heartbeat=null;
function sendHeartbeat(){api('/api/ping','POST',{}).catch(()=>{});void maybeNotifyUpdates();}
function startHeartbeat(){
  if(heartbeat)clearInterval(heartbeat);
  heartbeat=setInterval(sendHeartbeat,60000);
  document.addEventListener('visibilitychange',()=>{
    document.documentElement.classList.toggle('app-hidden',document.hidden);
    if(!document.hidden)sendHeartbeat();
  });
}
const saved = slug => state.favorites.includes(slug);
const updated = p => state.sharedEnabled?sharedUpdateInfo(p.slug).kind==='update':state.source==='live' && !!(state.installed[p.slug] && p.release && compareStableVersions(p.release.version,state.installed[p.slug].version)===1);
const updateCount = () => state.sharedEnabled?Object.keys(state.installed).filter(slug=>sharedUpdateInfo(slug).kind==='update').length:state.products.filter(updated).length;
const available = p => state.source==='live' && !!p.release && p.kind==='plugin' && p.tier!=='unconfigured';
const busy = () => state.job && ['queued','running'].includes(state.job.state);
const formatDate = d => d ? new Date(d * 1000).toLocaleDateString(undefined,{month:'short',day:'numeric',year:'numeric'}) : 'Not published';
const fmtExp = t => t ? formatDate(t) : 'No expiry specified';
const circle = (p,klass='') => `<div class="plugin-symbol ${p.kind==='app'?'symbol-app':p.kind==='tool'?'symbol-tool':''} ${klass}" aria-hidden="true">${escapeHTML(glyphs[p.slug]||'◈')}</div>`;

// Real Quick4 screenshots only: sourced from local renderer PNG + manifest +
// clean-source Git SHA. Never replace missing captures with a generated mock UI.
function quick4Shot(p, context='card') {
  const art=state.artworks[p.slug];
  if(!art || !/^[a-f0-9]{40}$/.test(art.source_commit))return '';
  const commit=art.source_commit.slice(0,12);
  return `<figure class="quick4-art quick4-${context}" aria-label="Real Quick4 UI screenshot of ${escapeHTML(p.name)} from commit ${commit}">
     <img src="/api/quick4/art/${encodeURIComponent(p.slug)}?sha=${commit}" alt="Real ${escapeHTML(p.name)} plugin UI at captured source commit ${commit}" loading="lazy" decoding="async" width="${Number(art.width)||800}" height="${Number(art.height)||450}">
     <figcaption><span class="quick4-led" aria-hidden="true"></span>ACTUAL PLUGIN UI <small>Quick4 · ${commit}</small></figcaption>
   </figure>`;
}
async function loadQuick4Artwork(redraw=false) {
  try {
    const data=await api('/api/quick4');
    state.artworks=data.artwork&&typeof data.artwork==='object'?data.artwork:{};
    if(redraw)render();
    return Object.keys(state.artworks).length;
  } catch (err) {
    state.artworks={};
    if(redraw)toast('Quick4 artwork scan failed: '+err.message,true);
    return 0;
  }
}

async function api(path, method='GET', body){
  const options={method,headers:{Accept:'application/json'}};
  if(method!=='GET') options.headers['X-Skelly-Hub-Token']=state.csrf;
  if(body!==undefined){options.headers['Content-Type']='application/json';options.body=JSON.stringify(body)}
  const res=await fetch(path,options);
  let data;
  try{data=await res.json()}catch{throw new Error('Hub returned an invalid response')}
  if(!res.ok)throw new Error(typeof(data.error||data.detail)==='string'?(data.error||data.detail):`Request failed (${res.status})`);
  return data;
}
function toast(text,isError=false){
  if($('#toast-layer').children.length>=3)$('#toast-layer').firstElementChild.remove();
  const node=document.createElement('div');node.className='toast'+(isError?' error':'');node.setAttribute('role','status');node.textContent=text;
  $('#toast-layer').append(node);setTimeout(()=>node.remove(),4500);
}
async function boot(){
  try{
    const info=await api('/api/boot');state.csrf=info.csrf;state.version=info.version||state.version;
    state.sharedEnabled=info.shared_enabled===true;
    state.releaseTrust=['pinned','legacy-development','invalid'].includes(info.release_trust)?info.release_trust:'unknown';
    $('.welcome-build').textContent='HUB / '+state.version;$('.footer-muted').textContent='· HUB BUILD '+state.version;
    // Show the welcome as soon as local preferences load, before remote catalog checks.
    const local=await api('/api/state');
    state.welcomeSeen=!!local.welcome_seen;state.showWelcome=!!local.show_welcome;
    state.lowPower=!!local.low_power;state.uiScale=local.ui_scale===100?100:85;
    state.apiURL=local.api_url||'';state.email=local.email||'';state.signedIn=!!local.signed_in;
    setPowerMode();applyUIScale();
    state.startupWarning=local.startup_warning||'';
    if(!state.welcomeSeen||state.showWelcome)openWelcome();
    startHeartbeat();
    // Show the local preview immediately while optional remote release checks run.
    // Continue Offline never waits for a configured but unreachable license server.
    try{
      const seeded=await api('/ui/catalog.json');
      if(Array.isArray(seeded.products)){state.products=seeded.products;render()}
    }catch{}
    await loadQuick4Artwork();
    await refresh(true,local);
  }catch(err){$('#app-content').innerHTML=`<div class="empty-state"><h2>Hub couldn't start</h2><p>${escapeHTML(err.message)}</p><button class="outline-button" onclick="location.reload()">TRY AGAIN</button></div>`}
}
async function refresh(silent=false,snapshot=null){
  if(state.refreshing)return;
  state.refreshing=true;
  const refreshBtn=$('#refresh-btn');if(refreshBtn){refreshBtn.classList.add('is-loading');refreshBtn.disabled=true;refreshBtn.setAttribute('aria-busy','true')}
  try{
    const [device,store,activity]=await Promise.all([snapshot?Promise.resolve(snapshot):api('/api/state'),api('/api/catalog'+(silent?'':'?fresh=1')),api('/api/activity').catch(()=>({jobs:[]}))]);
    state.installed=device.installed||{};state.updateNotifications=!!device.update_notifications;state.favorites=Array.isArray(device.favorites)?device.favorites:[];
    state.lowPower=!!device.low_power;state.uiScale=device.ui_scale===100?100:85;state.showWelcome=!!device.show_welcome;state.welcomeSeen=state.welcomeSeen||!!device.welcome_seen;state.vst3Path=device.vst3_path||'';state.installLocation=device.install_location||'system';setPowerMode();applyUIScale();
    state.activity=Array.isArray(activity.jobs)?activity.jobs:[];
    const activeJob=state.activity.find(j=>j.state==='running'||j.state==='queued');
    if(activeJob && (!state.job || !busy())){state.job=activeJob;startInstallPolling()}
    state.apiURL=device.api_url||'';state.email=device.email||'';state.signedIn=!!device.signed_in;
    state.products=store.products||[];state.source=store.source||'offline';state.reason=store.reason||'';
    if(state.sharedEnabled){await refreshShared();state.account=null;state.signedIn=false;state.email='';}
    else if(state.signedIn&&state.source==='live'){
      try{state.account=await api('/api/account')}catch(err){state.account=null;if(!silent)toast('License status unavailable: '+err.message,true)}
    }else state.account=null;
    render();if(welcomeVisible() && state.welcomeMode==='intro')renderWelcome();if(!silent)toast(state.sharedEnabled?(sharedFresh()?'Shared release library checked':'Shared update check unavailable'):state.source==='live'?'Catalog checked':'Showing the preview catalog');
  }catch(err){toast('Could not refresh: '+err.message,true);render()}
  finally{state.refreshing=false;if(refreshBtn){refreshBtn.classList.remove('is-loading');refreshBtn.disabled=false;refreshBtn.removeAttribute('aria-busy')}}
}
function setPage(page){
  if(searchTimer) {clearTimeout(searchTimer);searchTimer=null;}
  if(!pageNames[page])return;
  state.page=page;
  render();window.scrollTo({top:0,behavior:state.lowPower||matchMedia('(prefers-reduced-motion: reduce)').matches?'auto':'smooth'});
}
function status(p){
  if(updated(p))return {name:'Update ready',class:'update'};
  if(state.installed[p.slug])return {name:'Installed',class:'installed'};
  if(available(p))return {name:'Available now',class:'available'};
  if(p.release && state.source==='live' && p.kind!=='plugin')return {name:'Manual delivery',class:'muted'};
  return {name:'In development',class:'muted'};
}
function actionFor(p){
 if(state.sharedEnabled)return {label:'View shared account',action:'shared-account',disabled:false};
  const local=state.installed[p.slug];
  if(p.kind!=='plugin')return {label:'Delivery not available',action:'',disabled:true};
  if(!available(p))return {label:'Not released yet',action:'',disabled:true};
  if(busy())return {label:'Installation in progress',action:'',disabled:true};
  if(local?.version===p.release.version)return {label:'Installed on this PC',action:'installed',disabled:false};
  const verb=local?'Update':'Install';
  if(p.tier==='free')return {label:`${verb} free plugin`,action:'install'};
  const plan=state.account?.entitlements?.[p.slug]?.plan;
  if(['paid','trial'].includes(plan))return {label:`${verb} licensed plugin`,action:'install'};
  if(p.trial_days>0 && !['expired','revoked'].includes(plan))return {label:`Start ${p.trial_days}-day trial`,action:'trial'};
  return {label:'Buy license',action:'buy'};
}
function card(p){
  const st=status(p),action=actionFor(p),repo=safeRepo(p.repo);
  return `<article class="product-card" aria-label="${escapeHTML(p.name)}">
   <div class="card-head">${circle(p)}<button class="save-button ${saved(p.slug)?'is-saved':''}" data-action="favorite" data-slug="${escapeHTML(p.slug)}" aria-label="${saved(p.slug)?'Remove from saved':'Save for later'}: ${escapeHTML(p.name)}" title="${saved(p.slug)?'Remove from saved':'Save for later'}">${saved(p.slug)?'♥':'♡'}</button></div>
   ${quick4Shot(p)}<span class="card-type">${escapeHTML(categories[p.kind]||'Software')}</span>
   <h3>${escapeHTML(p.name)}</h3><p class="card-description">${escapeHTML(descriptions[p.slug]||p.description||'Part of the Skelly software ecosystem.')}</p>
   <div class="card-footer"><span class="release-status ${st.class}"><i></i>${st.name}</span>${p.release?`<span class="version">v${escapeHTML(p.release.version)}</span>`:''}</div>
   <div class="card-actions"><button class="action-button ${action.disabled?'muted-button':''}" data-action="${escapeHTML(action.action)}" data-slug="${escapeHTML(p.slug)}" ${action.disabled?'disabled':''}>${escapeHTML(action.label)}</button><button class="more-button" data-action="details" data-slug="${escapeHTML(p.slug)}" aria-label="Details for ${escapeHTML(p.name)}" title="View product details">↗</button></div>
  </article>`;
}
function skull(){return `<img class="skelly-skull" src="/ui/skelly-skull.png" width="44" height="44" alt="" loading="lazy" decoding="async">`;}
function hero(){return `<section class="hero"><div class="hero-copy"><div class="eyebrow">THE SKELLY UNIVERSE</div><h1>EVERYTHING SKELLY.<br><em>ONE HOME.</em></h1><p>One place for your sound, your tools and your next big idea. Discover, install, and keep your creative setup together.</p><div class="hero-buttons"><button class="action-button" data-action="discover">Explore the collection <span>↗</span></button><button class="outline-button" data-action="installed">My plugins <span>→</span></button></div></div><div class="hero-visual"><div class="radar-art"><img class="radar-image" src="/ui/skelly-radar.png" width="531" height="505" alt="Neon green Skelly skull surrounded by radar rings" fetchpriority="high" decoding="async"><span class="radar-sweep" aria-hidden="true"></span><span class="radar-pulse" aria-hidden="true"></span></div><small>SKELLY / SOUND WITH CHARACTER</small></div></section>`}
function recoveryNotice(){
  if(!state.startupWarning)return '';
  return `<div class="recovery-banner" role="status"><span class="recovery-symbol" aria-hidden="true">!</span><div><strong>Settings recovered</strong><small>${escapeHTML(state.startupWarning)}</small></div><button class="text-button" data-action="settings">Review settings ↗</button></div>`;
}
function banner(){
  const live=state.source==='live';
  return `${recoveryNotice()}<div class="connection-banner ${live?'online':''}"><span class="indicator">${live?'●':'◌'}</span><div><strong>${live?'Connected to Skelly releases':'Preview mode · releases not connected'}</strong><span>${live?'Catalog and release information come from your configured server.':'These are project previews — not downloadable builds or confirmed prices.'}</span></div><button class="text-button" data-action="${live?'refresh':'settings'}">${live?'Refresh':'Set up server'} ↗</button></div>`;
}
function workspacePulse(){
 const ready=state.products.filter(available).length;
 const installed=Object.keys(state.installed).length;
 return `<section class="workspace-pulse" aria-label="Workspace overview"><div class="pulse-title"><span class="pulse-glyph" aria-hidden="true">✳</span><span><strong>WORKSPACE STATUS</strong><small>${state.source==='live'?'Connected to releases':'Offline-first preview'}</small></span></div><div class="pulse-items"><div><small>LIBRARY</small><strong>${installed} installed</strong></div><div><small>RELEASES</small><strong>${state.source==='live'?ready+' available':'Not connected'}</strong></div><div><small>NEXT STEP</small><button class="pulse-link" data-action="${installed?'installed':'discover'}">${installed?'Manage library':'Explore catalog'} ↗</button></div></div></section>`;
}
function miniStats(){return `<div class="stats"><div class="stat"><span class="stat-icon">▦</span><div><strong>${state.products.length}</strong><small>In the universe</small></div></div><div class="stat"><span class="stat-icon">⬡</span><div><strong>${Object.keys(state.installed).length}</strong><small>Installed here</small></div></div><div class="stat"><span class="stat-icon">✦</span><div><strong>${state.favorites.length}</strong><small>Saved for later</small></div></div><div class="stat"><span class="stat-icon">↻</span><div><strong>${(state.sharedEnabled?(sharedFresh()||freeFresh()):state.source==='live')?updateCount():'—'}</strong><small>${(state.sharedEnabled?(sharedFresh()||freeFresh()):state.source==='live')?'Updates available':'Updates unverified'}</small></div></div></div>`}
function home(){
  const favorites=state.products.filter(p=>saved(p.slug)).slice(0,3);
  const featured=state.products.filter(p=>['skellytune-mini','skelly-deesser','skellymotion','checkmate'].includes(p.slug)).slice(0,4);
  const released=state.products.filter(available).slice(0,3);
  const count=updateCount();
  return `<div class="view-content">${hero()}${banner()}${workspacePulse()}${miniStats()}
    <section class="home-block"><div class="section-head"><div><div class="eyebrow">YOUR SPACE</div><h2>Pick up where you left off.</h2><p>Get to what matters without digging through menus.</p></div></div>
      <div class="quick-grid"><button class="quick-card" data-action="discover"><span class="quick-icon">▦</span><strong>Discover software</strong><small>Browse plugins, apps & creative tools</small><span class="quick-arrow">↗</span></button>
      <button class="quick-card" data-action="installed"><span class="quick-icon">⬡</span><strong>Manage your plugins</strong><small>${count?`${count} update${count===1?'':'s'} ready to install`:state.source==='live'?'View your installed collection':'Manage the plugins in your collection'}</small><span class="quick-arrow">↗</span></button>
      <button class="quick-card" data-action="licenses"><span class="quick-icon">◇</span><strong>My licenses</strong><small>Trials, purchases and device activation</small><span class="quick-arrow">↗</span></button></div></section>
    ${favorites.length?`<section class="home-block"><div class="section-head"><div><div class="eyebrow">YOUR SHORTLIST</div><h2>Saved for later</h2></div><button class="inline-link" data-action="saved-page">See all saved ↗</button></div><div class="product-grid compact-grid">${favorites.map(card).join('')}</div></section>`:''}
    ${released.length?`<section class="home-block"><div class="section-head"><div><div class="eyebrow">READY FOR YOUR WORKFLOW</div><h2>Available to install</h2></div><button class="inline-link" data-action="available-page">View all ↗</button></div><div class="product-grid compact-grid">${released.map(card).join('')}</div></section>`:''}
    <section class="home-block"><div class="section-head"><div><div class="eyebrow">FROM THE SKELLY LAB</div><h2>Built for creators.</h2><p>Explore what's taking shape. Items without published releases remain previews.</p></div><button class="inline-link" data-action="discover">Full collection ↗</button></div><div class="spotlight-grid">${featured.map(p=>`<button class="spotlight" data-action="details" data-slug="${escapeHTML(p.slug)}">${state.artworks[p.slug]?`<img class="spotlight-thumb" src="/api/quick4/art/${encodeURIComponent(p.slug)}?sha=${state.artworks[p.slug].source_commit.slice(0,12)}" alt="" loading="lazy" decoding="async">`:circle(p)}<span><strong>${escapeHTML(p.name)}</strong><small>${escapeHTML(categories[p.kind]||'Software')} · ${status(p).name}</small></span><b>↗</b></button>`).join('')}</div></section>
    <section class="welcome-strip"><div class="welcome-icon">${skull()}</div><div><h3>Made to create. Built to belong.</h3><p>Skelly Hub is your personal entry point to the whole Skelly creative ecosystem. We'll only call a release available when there's a real published package.</p></div><button class="outline-button" data-action="help">How it works ↗</button></section>
  </div>`;
}
function filteredProducts(){
  const q=state.query.trim().toLowerCase();
  const list=state.products.filter(p=>{
    const searchable=[p.name,p.slug,p.description,descriptions[p.slug],categories[p.kind]].join(' ').toLowerCase();
    if(q&&!searchable.includes(q))return false;
    switch(state.filter){
      case 'available':return available(p);
      case 'saved':return saved(p.slug);
      case 'plugins':return p.kind==='plugin';
      case 'apps':return p.kind!=='plugin';
      case 'developing':return !available(p);
      default:return true;
    }
  });
  if(state.sort==='name')list.sort((a,b)=>a.name.localeCompare(b.name));
  if(state.sort==='ready')list.sort((a,b)=>Number(available(b))-Number(available(a))||a.name.localeCompare(b.name));
  return list;
}
function productResults(){
  const list=filteredProducts();
  return `<div class="results-top"><span>${list.length} ${list.length===1?'product':'products'}</span>${state.source==='offline'?'<span>PREVIEW CATALOG</span>':''}</div>${list.length?`<div class="product-grid" id="product-grid">${list.map(card).join('')}</div>`:`<div class="empty-state"><span class="empty-icon">⌕</span><h3>Nothing matches yet</h3><p>${state.filter==='available'?'No verified releases are published right now.':'Try another search or a different collection filter.'}</p><button class="outline-button" data-action="clear-filters">Show everything</button></div>`}`;
}
function discover(){
 const filters=[['all','All'],['available','Available now'],['plugins','Plugins'],['apps','Apps & tools'],['saved','Saved ♥'],['developing','In development']];
 return `<div class="view-content"><header class="page-header"><div><div class="eyebrow">THE COLLECTION</div><h1>Find your next sound.</h1><p>Browse the Skelly ecosystem. Save your favorites and come back when a release is ready.</p></div></header>${banner()}
 <div class="browse-panel"><div class="browse-search"><span aria-hidden="true">⌕</span><input id="search-input" type="search" aria-label="Search Skelly products" placeholder="Search plugins, apps, effects..." value="${escapeHTML(state.query)}" autocomplete="off"><kbd>/</kbd></div><div class="filter-row">${filters.map(([id,label])=>`<button class="filter-pill ${state.filter===id?'active':''}" data-filter="${id}" aria-pressed="${state.filter===id}">${label}</button>`).join('')}</div><div class="sort-row"><label for="sort-input">SORT BY</label><select id="sort-input" aria-label="Sort products"><option value="curated" ${state.sort==='curated'?'selected':''}>Featured order</option><option value="name" ${state.sort==='name'?'selected':''}>Name A–Z</option><option value="ready" ${state.sort==='ready'?'selected':''}>Available first</option></select></div></div>
 ${freeSection()}<div id="product-results">${productResults()}</div></div>`;
}
function activityPanel(){
 const entries=[...state.activity].sort((a,b)=>String(b.created_at||b.id).localeCompare(String(a.created_at||a.id))).slice(0,6);
 if(!entries.length)return '';
 return `<section class="activity-panel"><div class="section-head"><div><div class="eyebrow">RECENT ACTIVITY</div><h2>Installation activity</h2><p>Progress and results for this running Hub session.</p></div></div><div class="activity-list">${entries.map(j=>`<div class="activity-item"><div class="activity-mark ${escapeHTML(j.state)}">${j.state==='completed'?'✓':j.state==='failed'?'!':'↓'}</div><div><strong>${escapeHTML(product(j.slug)?.name||j.slug)}</strong><small>${escapeHTML(j.error||j.message||j.state)}</small></div><span class="activity-status">${escapeHTML(j.state)} · ${Number(j.percent)||0}%</span></div>`).join('')}</div></section>`;
}
function installedPage(){
  const entries=Object.values(state.installed),live=state.source==='live';
  return `<div class="view-content"><header class="page-header row-header"><div><div class="eyebrow">YOUR LOCAL LIBRARY</div><h1>My plugins.</h1><p>Installed VST3 bundles managed by Skelly Hub on this Windows account.</p></div><button class="outline-button" data-action="refresh">↻ Check for updates</button></header>${banner()}
  ${entries.length?`<div class="detail-list">${entries.map(i=>{
   const p=product(i.slug),shared=state.sharedLibrary?.products?.find(p=>p.slug===i.slug),u=state.sharedEnabled?sharedUpdateInfo(i.slug):null,upd=u?u.kind==='update':p&&updated(p),repo=p?safeRepo(p.repo):'';
   return `<article class="detail-card"><div class="detail-info">${circle(p||{slug:i.slug,kind:'plugin'})}<div><h3>${escapeHTML(shared?.name||p?.name||i.slug)}</h3><span class="release-status ${upd?'update':'installed'}"><i></i>${u?escapeHTML(u.label):upd?'Update available':live?'Installed · no newer catalog version':'Installed · update check unavailable'}</span><p>Version ${escapeHTML(i.version)} · ${escapeHTML(i.installed_at||'install date unknown')}</p><p class="pathline">${escapeHTML(i.path||'Managed install path unavailable')}</p></div></div><div class="detail-actions">${u?sharedInstallButton(i.slug):upd?`<button class="action-button" data-action="install" data-slug="${escapeHTML(i.slug)}">Update to ${escapeHTML(p.release.version)}</button>`:''}<button class="outline-button" data-action="uninstall" data-slug="${escapeHTML(i.slug)}">Uninstall</button>${repo?`<a class="more-button" href="${escapeHTML(repo)}" target="_blank" rel="noopener noreferrer" aria-label="Open repository">↗</a>`:''}</div></article>`;
  }).join('')}</div>`:`<div class="empty-state roomy"><span class="empty-icon">⬡</span><h3>Your collection starts here.</h3><p>When verified Skelly VST3 builds are published, you can install and manage them in one place. Your current catalog is ${live?'connected':'in preview mode'}.</p><button class="action-button" data-action="discover">Discover Skelly software ↗</button></div>`}
  ${activityPanel()}<p class="muted-note">Close your DAW before updating or uninstalling. You may need to rescan plugins in FL Studio or restart another host to see changes.</p></div>`;
}

async function refreshShared(){
 try{state.sharedStatus=await api('/api/shared/status')}
 catch(e){state.sharedStatus=null;state.sharedLibrary=null;state.sharedCheckedAt=0;state.freeCatalog=null;state.freeCheckedAt=0;toast(e.message,true);return}
 try{
  state.sharedLibrary=state.sharedStatus.signed_in?await api('/api/shared/library'):null;
  state.sharedCheckedAt=state.sharedLibrary?Date.now():0;
 }catch(e){state.sharedLibrary=null;state.sharedCheckedAt=0;toast(e.message,true);}
 try{
  state.freeCatalog=state.sharedStatus.free_delivery?(await api('/api/shared/free-catalog')).releases:null;
  state.freeCheckedAt=Array.isArray(state.freeCatalog)?Date.now():0;
 }catch(e){state.freeCatalog=null;state.freeCheckedAt=0;}
}
async function sharedAction(action){
 try{
  state.sharedStatus=await api('/api/shared/'+action,'POST',{});
  state.sharedLibrary=null;state.sharedCheckedAt=0;
  if(state.sharedStatus.signed_in){state.sharedLibrary=await api('/api/shared/library');state.sharedCheckedAt=Date.now();}
  render();
 }catch(e){toast(e.message,true);await refreshShared();render();}
}
// Compare canonical stable versions numerically. Legacy/prerelease versions
// require review instead of assuming an available release is an upgrade.
function stableParts(v){
 if(typeof v!=='string'||!/^(0|[1-9]\d{0,9})\.(0|[1-9]\d{0,9})\.(0|[1-9]\d{0,9})$/.test(v))return null;
 const n=v.split('.').map(Number);return n.every(x=>x<=4294967295)?n:null;
}
function compareStableVersions(a,b){
 const x=stableParts(a),y=stableParts(b);if(!x||!y)return null;
 for(let i=0;i<3;i++){if(x[i]>y[i])return 1;if(x[i]<y[i])return -1}return 0;
}
function latestSharedRelease(versions){
 if(!Array.isArray(versions)||!versions.length||versions.length>32||versions.some(v=>!stableParts(v)))return '';
 return versions.reduce((a,b)=>compareStableVersions(a,b)===1?a:b);
}
// Opt-in checks while the Hub is visible, signed in and idle. This is
// discovery only; the signed installer remains a separate explicit action.
async function maybeNotifyUpdates(now=Date.now()){
 if(!state.updateNotifications||!state.sharedEnabled||!state.sharedStatus?.signed_in||document.hidden||busy()||state.refreshing||state.sharedActivationBusy||state.updateChecking)return;
 if(now<state.updateAttemptAt||now-state.updateAttemptAt<15*60*1000)return;
 state.updateAttemptAt=now;state.updateChecking=true;
 // Do not compete with account changes or silently apply stale responses.
 const oldStatus=state.sharedStatus;
 try{
  const lib=await api('/api/shared/library');
  if(!state.updateNotifications||state.sharedStatus!==oldStatus||!state.sharedStatus?.signed_in)return;
  state.sharedLibrary=lib;state.sharedCheckedAt=Date.now();
  const pending=Object.keys(state.installed).sort().map(slug=>({slug,...sharedUpdateInfo(slug)})).filter(x=>x.kind==='update');
  const key=pending.map(x=>x.slug+':'+x.version).join('|');
  if(key&&key!==state.updateNoticeKey)toast(pending.length+' verified release listing'+(pending.length===1?' has':'s have')+' an update. Open My plugins to review.');
  state.updateNoticeKey=key;
  if(['home','installed','licenses'].includes(state.page)&&!document.hidden)render();
 }catch{
  if(state.sharedStatus===oldStatus){state.sharedLibrary=null;state.sharedCheckedAt=0;if(['home','installed','licenses'].includes(state.page)&&!document.hidden)render();}
 }finally{state.updateChecking=false}
}
function sharedFresh(){return !!state.sharedLibrary&&!!state.sharedStatus?.signed_in&&Date.now()>=state.sharedCheckedAt&&Date.now()-state.sharedCheckedAt<15*60*1000}
function freeFresh(){return !!state.sharedStatus?.free_delivery&&Array.isArray(state.freeCatalog)&&Date.now()>=state.freeCheckedAt&&Date.now()-state.freeCheckedAt<15*60*1000}
function freeUpdateInfo(slug){
 if(!freeFresh())return null;
 const versions=state.freeCatalog.filter(p=>p.slug===slug).map(p=>p.version);
 const version=latestSharedRelease(versions);
 if(!version)return null;
 const local=state.installed[slug];
 if(!local)return {kind:'install',label:'Install free '+version,version,free:true};
 const cmp=compareStableVersions(version,local.version);
 if(cmp===null||cmp<0)return {kind:'review',label:'Installed version requires review',version:'',free:true};
 return {kind:cmp>0?'update':'current',label:cmp>0?'Update to '+version:'Up to date',version,free:true};
}
function freeSection(){
 if(!state.sharedEnabled||!state.sharedStatus?.free_delivery)return '';
 if(!freeFresh())return '<section class="surface settings-card"><h3>Free releases</h3><p>Check the signed catalog before installing.</p></section>';
 const items=[...new Map(state.freeCatalog.map(p=>[p.slug,p])).values()];
 return '<div class="section-head"><div><h2>Free releases</h2><p>No account or activation required. Close your DAW before installation.</p></div></div><section class="surface shared-products">'+(items.length?items.map(p=>'<article><div><h3>'+escapeHTML(p.name)+'</h3><p>'+escapeHTML(freeUpdateInfo(p.slug)?.label||'Release unavailable')+'</p></div><span class="card-type">FREE</span>'+sharedInstallButton(p.slug,true)+'</article>').join(''):'<p>No verified free releases available.</p>')+'</section>';
}
function sharedUpdateInfo(slug){
 const free=freeUpdateInfo(slug);if(free)return free;
 const p=state.sharedLibrary?.products?.find(p=>p.slug===slug),local=state.installed[slug];
 if(!sharedFresh()||!p)return {kind:'unknown',label:'Update check unavailable',version:''};
 if(p.tier!=='paid'||!p.owned)return {kind:'unknown',label:p.tier==='free'?'Free delivery not configured':'Ownership required',version:''};
 const version=latestSharedRelease(p.release_versions);
 if(!version)return {kind:'unavailable',label:'No eligible release available',version:''};
 if(!local)return {kind:'install',label:'Install '+version,version};
 const cmp=compareStableVersions(version,local.version);
 if(cmp===null)return {kind:'review',label:'Installed version requires review',version:''};
 if(cmp<0)return {kind:'ahead',label:'Installed version is newer than available release',version:''};
 return {kind:cmp>0?'update':'current',label:cmp>0?'Update to '+version:'Up to date',version};
}
function sharedInstallButton(slug,allowInstall=false){
 const u=sharedUpdateInfo(slug);
 if(!(u.free?state.sharedStatus?.free_delivery:state.sharedStatus?.native_activation)||!(u.kind==='update'||allowInstall&&u.kind==='install'||allowInstall&&u.kind==='current'))return '';
 const label=u.kind==='current'?'Reinstall '+u.version:u.label;
 return '<button class="action-button" data-action="'+(u.free?'free-install':'shared-install')+'" data-slug="'+escapeHTML(slug)+'" '+(busy()||state.sharedActivationBusy?'disabled':'')+'>'+escapeHTML(label)+'</button>';
}
function sharedLicensesPage(){
 const s=state.sharedStatus||{},lib=state.sharedLibrary;
 const money=v=>new Intl.NumberFormat('en-US',{style:'currency',currency:'USD'}).format((v||0)/100);
 let html='<div class="view-content"><header class="page-header"><div class="eyebrow">SHARED SKELLY ACCOUNT</div><h1>One account. All Skelly.</h1><p>Secure browser passkeys, your product library and referral rewards.</p></header>';
 html+='<section class="surface settings-card"><h3>'+ (s.signed_in?'Connected to Skell License':'Connect your account')+'</h3>';
 if(s.pending){
   html+='<p>Compare the code in your browser with this code. Only approve a sign-in you initiated.</p><div class="shared-code">'+escapeHTML(s.code||'')+'</div>';
   const target=s.approval_url||'';
   if(/^https:\/\/[a-z0-9.-]+(?::[0-9]+)?\/hub\/approve#[a-f0-9]{64}$/.test(target))html+='<a class="action-button full" href="'+escapeHTML(target)+'" target="_blank" rel="noopener noreferrer">Open secure passkey approval ↗</a>';
   html+='<button class="action-button full" data-action="shared-complete">I approved · finish connecting</button><button class="modal-switch" data-action="shared-cancel">Cancel request</button>';
 }else if(s.signed_in){
   html+='<p>Shared session is held in memory by the native Hub, not in this web page. Existing offline licenses remain unchanged.</p><button class="action-button full" data-action="shared-refresh">Check for updates</button><button class="modal-switch" data-action="shared-logout">Sign out</button>';
 }else{
   html+='<p>Use an existing registered Skelly passkey. No password or browser session is transferred to the Hub.</p><button class="action-button full" data-action="shared-begin">Connect with passkey →</button>';
 }
 html+='<p class="hint">Development integration: signed installation requires pinned Windows trust and a qualified release. New-account enrollment and payment checkout are not enabled here.</p></section>';
 if(lib){
  html+='<div class="license-layout"><section class="surface"><div class="eyebrow">ACCOUNT</div><h3>'+(lib.founder?'Founder':'Customer')+'</h3><p>'+ (lib.founder?'Complimentary entitlements are read from the same ownership ledger.':'Ownership is retrieved from the shared Store ledger.')+'</p></section><section class="surface"><div class="eyebrow">BRING A FRIEND</div><h3>'+money(lib.available_credit_cents)+'</h3><p>'+money(lib.pending_credit_cents)+' pending · '+money(lib.reserved_credit_cents)+' reserved</p><p>Referral code: <code class="shared-referral">'+escapeHTML(lib.referral_code||'')+'</code></p></section></div>';
  html+='<div class="section-head"><div><h2>My product library</h2><p>Shared ownership and eligible versions. Close your DAW before installing or updating.</p></div></div><section class="surface shared-products">';
  for(const p of lib.products||[]){const u=sharedUpdateInfo(p.slug);html+='<article><div><h3>'+escapeHTML(p.name)+'</h3><p>'+ (p.tier==='free'?'Free · no license required':p.owned?'Owned · '+p.devices.length+' / '+p.device_limit+' devices':money(p.price_cents)+' · not owned')+'</p>'+ (state.installed[p.slug]?'<p class="shared-update-label">'+escapeHTML(u.label)+'</p>':'')+'</div><span class="card-type">'+(p.tier==='free'?'FREE':p.owned?'OWNED':'STORE')+'</span>'+ (s.native_activation&&p.owned&&p.tier==='paid'?'<button class="action-button" data-action="shared-activate" data-slug="'+escapeHTML(p.slug)+'" '+(state.sharedActivationBusy?'disabled':'')+'>Activate this PC</button>':'')+sharedInstallButton(p.slug,true)+'</article>';}
  if(!lib.products?.length)html+='<p>No products configured in this shared catalog.</p>';
  html+='</section>';
 }
 return html+'</div>';
}

function licensesPage(){
 if(state.sharedEnabled)return sharedLicensesPage();
 const records=state.account?.entitlements?Object.entries(state.account.entitlements).filter(([,x])=>x.plan!=='none'):[];
 return `<div class="view-content"><header class="page-header"><div class="eyebrow">YOUR SKELLY ACCOUNT</div><h1>Licenses, made simple.</h1><p>Keep track of trials, purchases and the devices linked to your products.</p></header>${banner()}
 <div class="license-layout"><section class="surface"><div class="surface-icon">◇</div><h3>${state.signedIn?'Your account':'One account, every Skelly product.'}</h3><p>${state.signedIn?`Signed in as <strong>${escapeHTML(state.email)}</strong>.`: 'Sign in to unlock purchases, start trials and activate devices.'}</p><button class="action-button full" data-action="${state.signedIn?'logout':'signin'}">${state.signedIn?'Sign out':'Sign in or create account'} →</button><div class="help-steps"><strong>GOOD TO KNOW</strong><p>Free plugins don't need a purchase. A trial begins only when you start it, and you won't be charged automatically. Paid license activation currently allows up to two devices.</p></div></section>
 <section class="surface"><div class="surface-icon">✳</div><h3>Redeem a license.</h3><p>Have a redemption code from Skelly? Add the product to your account here.</p><form id="redeem-form"><label class="field-label" for="key-input">LICENSE CODE</label><input id="key-input" class="input" name="code" autocomplete="off" placeholder="Enter license code" required><button class="action-button full" type="submit" ${state.signedIn?'':'disabled'}>Redeem code →</button></form><p class="hint">Codes are checked against your publisher's secure license server.</p></section></div>
 <div class="section-head"><div><h2>My products & trials</h2><p>${state.account?'Entitlements from the connected license server.':'Connect and sign in to see your entitlements.'}</p></div><span class="section-tag">${records.length} records</span></div>
 ${records.length?`<div class="detail-list">${records.map(([slug,e])=>`<div class="detail-card"><div class="detail-info">${circle(product(slug)||{slug,kind:'plugin'})}<div><h3>${escapeHTML(product(slug)?.name||slug)}</h3><p>${e.plan==='trial'?`Trial ends ${escapeHTML(fmtExp(e.expires_at))}`:e.plan==='paid'?'Purchased · online revocation rules apply':'Expired, revoked or inactive'}</p><span class="release-status ${e.plan==='paid'?'installed':e.plan==='trial'?'update':'muted'}"><i></i>${escapeHTML(e.plan)}</span></div></div><div class="detail-actions">${['paid','trial'].includes(e.plan)?`<button class="outline-button" data-action="activate" data-slug="${escapeHTML(slug)}">Activate this PC</button><button class="outline-button" data-action="deactivate" data-slug="${escapeHTML(slug)}">Release this PC</button>`:''}</div></div>`).join('')}</div>`:`<div class="empty-state"><span class="empty-icon">◇</span><h3>No licenses to show yet.</h3><p>When you start a trial, redeem a code, or purchase a product, it will show up here.</p></div>`}
 <p class="muted-note">Licenses are generated by your server. Paid VST3 binaries must independently validate license signatures before these controls can enforce access inside the plugin.</p></div>`;
}
function helpPage(){return `<div class="view-content"><header class="page-header"><div class="eyebrow">GET STARTED</div><h1>Make yourself at home.</h1><p>Everything you need to understand how the hub works, in one place.</p></header>
 <div class="help-grid"><article class="surface"><div class="surface-icon">①</div><h3>Discover</h3><p>Explore the library and press the heart to save interesting products. Unreleased items are clearly marked; they cannot be installed yet.</p><button class="inline-link" data-action="discover">Explore products ↗</button></article>
 <article class="surface"><div class="surface-icon">②</div><h3>Install</h3><p>Once a verified VST3 release is available, Skelly Hub downloads it, checks its checksum, and installs it to the VST3 folder selected in Settings.</p><button class="inline-link" data-action="installed">Manage installs ↗</button></article>
 <article class="surface"><div class="surface-icon">③</div><h3>Create</h3><p>Restart your DAW or rescan plugins when installation finishes. Your purchases and trials live under your Skelly account.</p><button class="inline-link" data-action="licenses">Open licenses ↗</button></article></div>
 <section class="surface help-faq"><h2>Frequently asked questions</h2>
 <details><summary>Where do plugins install?</summary><p>On Windows, the default is <code>C:\Program Files\Common Files\VST3</code>, which FL Studio scans. Installing there may require administrator permission. The alternative per-user directory is intended for development and may not be detected by FL Studio.</p></details>
 <details><summary>Can I install SkellyMotion or FLP Modifier here?</summary><p>Not yet. This version manages Windows VST3 plugins only. Desktop apps are visible in the ecosystem but do not offer installer downloads until support is implemented and those releases are published.</p></details>
 <details><summary>Can I try a paid plugin?</summary><p>Only if its publisher has enabled a free trial and published a downloadable build. Trials begin at activation, and they never automatically convert into a paid purchase.</p></details>
 <details><summary>Why can't I download a product?</summary><p>Most items are previews until a release, license tier, and package checks are published. Offline mode also cannot verify current release availability.</p></details>
 <details><summary>What happens if an installation fails?</summary><p>The installer checks the ZIP and hash before replacement. Managed VST3 updates are staged with rollback for failed replacements. If a problem remains, collect the diagnostics below.</p></details>
 </section><section class="surface support-box"><div><h3>Need help troubleshooting?</h3><p>Copy a diagnostic summary without your password, session token, license key or local file paths.</p></div><button class="outline-button" data-action="diagnostics">Copy diagnostics ↗</button></section></div>`}
function settingsPage(){return `<div class="view-content"><header class="page-header"><div class="eyebrow">PREFERENCES</div><h1>Make it yours.</h1><p>Keep your creative home connected, simple and secure.</p></header>${recoveryNotice()}
 <section class="surface settings-card"><div class="surface-icon">⌁</div><h3>Release & license server</h3><p>Connect to your actual Skelly server when it's deployed. The preview library is always available before launch.</p><form id="settings-form"><label class="field-label" for="server-input">SERVER URL</label><input id="server-input" class="input" name="api_url" type="url" autocomplete="url" placeholder="https://hub.skellyr.uno" value="${escapeHTML(state.apiURL)}"><p class="hint">For a production server, use HTTPS. Local testing permits http://127.0.0.1:8765. Changing the server signs you out.</p><button class="action-button full" type="submit">Save connection →</button></form>
 <label class="field-label" for="install-location-input">PLUGIN INSTALL DESTINATION</label><select class="input" id="install-location-input" aria-label="Plugin install destination"><option value="system" ${state.installLocation==='system'?'selected':''}>System VST3 · FL Studio compatible (recommended)</option><option value="user" ${state.installLocation==='user'?'selected':''}>Per-user VST3 · developer use</option></select><p class="hint">System installations can require administrator permission. Existing managed plugins stay in their original folder when updating; changing this option affects new installations.</p>
 <div class="system-details"><div><span>SERVER STATUS</span><strong>${state.source==='live'?'Connected':'Preview / unverified'}</strong></div><div><span>VST3 INSTALL LOCATION</span><code>${escapeHTML(state.vst3Path||'Local VST3 directory')}</code></div><div><span>LICENSE FILE LOCATION</span><code>%APPDATA%\\Skelly\\Licenses</code></div><div><span>CLIENT VERSION</span><strong>${escapeHTML(state.version)}</strong></div><div><span>RELEASE TRUST</span><strong>${state.releaseTrust==='pinned'?'Pinned publisher key · signatures required':state.releaseTrust==='invalid'?'Invalid configuration · installs blocked':state.releaseTrust==='legacy-development'?'Legacy QA · publisher trust not configured':'Not verified'}</strong></div></div><div class="detail-actions settings-tools"><button class="outline-button" data-action="open-vst3">↗ Open plugin folder</button><button class="outline-button" data-action="copy-vst3">⧉ Copy folder path</button></div><p class="hint">For FL Studio, use the System VST3 destination. In FL Studio → Options → Manage plugins, run Find installed plugins. Custom scan paths are not supported for VST3.</p></section>
 <section class="surface settings-card"><div class="surface-icon">◈</div><h3>Performance & display</h3><p>Skelly Hub now starts in a compact 85% layout. Switch back to original-sized controls whenever you prefer, without changing your system display settings.</p>
 <label class="preference-toggle"><span><strong>Compact interface · 15% smaller</strong><small>More room for your library · recommended</small></span><input id="compact-ui-input" type="checkbox" ${state.uiScale===85?'checked':''} aria-label="Use compact interface"><span class="toggle-track" aria-hidden="true"></span></label>
 <label class="preference-toggle"><span><strong>Show welcome on startup</strong><small>Show “Your plugin universe” whenever SkellyHub opens; first launch always shows it</small></span><input id="show-welcome-input" type="checkbox" ${state.showWelcome?'checked':''} aria-label="Show welcome screen on startup"><span class="toggle-track" aria-hidden="true"></span></label>
  ${state.sharedEnabled?`<label class="preference-toggle"><span><strong>Update notifications</strong><small>Check shared releases while Hub is open. Never install automatically.</small></span><input id="update-notifications-input" type="checkbox" ${state.updateNotifications?'checked':''} aria-label="Update notifications"><span class="toggle-track" aria-hidden="true"></span></label>`:''}
  <label class="preference-toggle"><span><strong>Low-power display mode</strong><small>Pause ambient animation and simplify shadows on slower PCs</small></span><input id="low-power-input" type="checkbox" ${state.lowPower?'checked':''} aria-label="Low-power display mode"><span class="toggle-track" aria-hidden="true"></span></label><p class="hint">These preferences are saved locally. The welcome screen never forces sign-in.</p><button class="outline-button welcome-preview-link" data-action="open-welcome">↗ Preview welcome screen</button></section>
 <section class="surface settings-card quick4-settings"><div class="surface-icon">◉</div><h3>Real plugin artwork · Quick4</h3><p>SkellyHub displays genuine native plugin editor screenshots captured by SkellCore Quick4. No generated preview images or remote artwork downloads.</p>
 <div class="quick4-settings-status"><span class="quick4-led" aria-hidden="true"></span><strong>${Object.keys(state.artworks).length} verified local screenshot${Object.keys(state.artworks).length===1?'':'s'}</strong></div>
 <p class="hint">Captures are read from your local Skelly/Quick4/captures folder. Each must have a clean-source build report, matching four-scene manifest and exact Git commit. Run Quick4 separately when you update a plugin, then rescan here; nothing compiles in the background.</p>
 <button class="outline-button" data-action="quick4-rescan">↻ Rescan Quick4 screenshots</button></section>
 <section class="surface settings-card"><div class="surface-icon">↶</div><h3>Skell Recovery</h3><p>Inspect the selected Hub version, recent update outcomes and package integrity. This read-only check does not change your installation or customer data.</p><button class="outline-button" data-action="recovery-report">View recovery report</button><p class="hint">Local report only. Nothing is sent automatically.</p></section>
 <section class="surface settings-card"><div class="surface-icon">⛭</div><h3>Maintenance & privacy</h3><p>Favorites are stored on this computer. Account session data uses operating-system protection on Windows. Skelly Hub doesn't run executable code extracted from plugin ZIPs.</p><div class="detail-actions"><button class="outline-button" data-action="refresh">↻ Refresh catalog</button><button class="outline-button" data-action="health">Run health check</button><button class="outline-button" data-action="diagnostics">Copy diagnostics</button><button class="outline-button" data-action="quit">Close hub</button></div></section></div>`}
function render(){
  // Refreshing a catalog should not throw away an in-progress search or its
  // keyboard cursor just because the surrounding results were repainted.
  const active=document.activeElement;
  const refocus=active && (active.id==='search-input'||active.id==='sort-input') ? active.id : '';
  const cursor=refocus==='search-input' ? [active.selectionStart,active.selectionEnd] : null;
  $('#crumb-page').textContent=pageNames[state.page]||'HOME';
  document.querySelectorAll('.nav-button').forEach(b=>{const active=b.dataset.nav===state.page;b.classList.toggle('active',active);b.setAttribute('aria-current',active?'page':'false')});
  $('#nav-installed-count').textContent=Object.keys(state.installed).length;
  $('#connection-caption').textContent=state.source==='live'?'Releases connected':'Preview mode';
  $('#catalog-mode-label').textContent=state.source==='live'?'RELEASES CONNECTED':'PREVIEW LIBRARY';
  $('.side-status-dot').classList.toggle('live',state.source==='live');
  $('.small-led').classList.toggle('live',state.source==='live');
  $('#account-name').textContent=state.email||'SKELLY ACCOUNT';
  $('#account-sub').textContent=state.signedIn?'Manage your licenses':'Your creative identity';
  $('#top-account-btn').innerHTML=state.signedIn?'MY ACCOUNT <span>→</span>':'SIGN IN <span>→</span>';
  const jobBtn=$('#job-status');jobBtn.hidden=!busy();if(busy())jobBtn.textContent=`↓ ${state.job.percent||0}% · Installing`;
  if(state.sharedEnabled){$('#account-name').textContent=state.sharedStatus?.signed_in?'SKELLY ACCOUNT':'CONNECT ACCOUNT';$('#account-sub').textContent=state.sharedStatus?.signed_in?'Shared library':'Passkey sign-in';$('#top-account-btn').textContent=state.sharedStatus?.signed_in?'MY ACCOUNT →':'CONNECT →';}
  const pages={home,discover,installed:installedPage,licenses:licensesPage,help:helpPage,settings:settingsPage};
  $('#app-content').innerHTML=(pages[state.page]||home)();
  if(state.sharedEnabled&&state.page==='settings'){const form=$('#settings-form');if(form){form.hidden=true;const hint=document.createElement('p');hint.className='hint';hint.textContent='Shared HTTPS authority is pinned by this development build. Legacy connection settings are preserved but disabled.';form.after(hint);}}
  if(refocus){
    const replacement=document.getElementById(refocus);
    if(replacement){
      replacement.focus({preventScroll:true});
      if(cursor&&cursor.every(Number.isInteger))replacement.setSelectionRange(cursor[0],cursor[1]);
    }
  }
}
let returnFocus=null;
function dialog(content,wide=false){
  const layer=$('#dialog-layer');if(layer.hidden)returnFocus=document.activeElement;
  layer.hidden=false;layer.innerHTML=`<div class="dialog ${wide?'dialog-wide':''}" role="dialog" aria-modal="true" aria-label="Skelly Hub dialog">${content}</div>`;
  layer.querySelector('[autofocus],button,input')?.focus();
}
function closeDialog(){
  $('#dialog-layer').hidden=true;$('#dialog-layer').innerHTML='';
  if(returnFocus?.isConnected)returnFocus.focus();returnFocus=null;
}
function authDialog(mode='login'){
 if(state.sharedEnabled){setPage('licenses');return;}
  dialog(`<div class="dialog-header"><h2>${mode==='login'?'Welcome back.':'Join the Skelly universe.'}</h2><button class="dialog-close" data-action="close" aria-label="Close">×</button></div><p class="modal-desc">${mode==='login'?'Sign in to manage your purchases, trials and plugins.':'Create one account for the Skelly products you own.'}</p>
  <form id="auth-form" data-mode="${mode}"><label class="field-label" for="auth-email">EMAIL</label><input id="auth-email" class="input" type="email" name="email" autocomplete="username" required autofocus placeholder="you@example.com" value="${escapeHTML(state.email)}"><label class="field-label" for="auth-password">${mode==='login'?'PASSWORD':'PASSWORD · AT LEAST 12 CHARACTERS'}</label><input id="auth-password" class="input" type="password" name="password" autocomplete="${mode==='login'?'current-password':'new-password'}" ${mode==='login'?'':'minlength="12"'} required><button class="action-button full" type="submit">${mode==='login'?'Sign in':'Create account'} →</button></form><button class="modal-switch" data-action="${mode==='login'?'create-account':'signin'}">${mode==='login'?'New here? Create an account':'Already have an account? Sign in'}</button>`);
}
function details(slug){
 const p=product(slug);if(!p)return;
 const st=status(p),act=actionFor(p),repo=safeRepo(p.repo);
 dialog(`<div class="dialog-header"><div class="eyebrow">SKELLY PRODUCT PROFILE</div><button class="dialog-close" data-action="close" aria-label="Close">×</button></div><div class="product-detail-top">${circle(p)}<div><span class="card-type">${escapeHTML(categories[p.kind]||'Software')}</span><h2>${escapeHTML(p.name)}</h2></div></div><p class="modal-desc">${escapeHTML(descriptions[p.slug]||p.description||'Part of the Skelly universe.')}</p>${quick4Shot(p,'detail')}<div class="detail-facts"><div><span>AVAILABILITY</span><strong>${st.name}</strong></div><div><span>RELEASE</span><strong>${p.release?`Version ${escapeHTML(p.release.version)}`:'Not published'}</strong></div><div><span>LICENSE</span><strong>${p.tier==='unconfigured'?'Not configured':p.tier==='free'?'Free':p.tier==='paid'?`Paid${p.display_price?' · '+escapeHTML(p.display_price):''}`:'Not specified'}</strong></div>${p.release?`<div><span>PUBLISHED</span><strong>${escapeHTML(formatDate(p.release.published_at))}</strong></div>`:''}</div>
 ${!p.release?'<p class="note-panel">This is a project preview, not a shipping product. No build, price or launch date is implied.</p>':''}
 <div class="detail-modal-actions"><button class="action-button ${act.disabled?'muted-button':''}" data-action="${escapeHTML(act.action)}" data-slug="${escapeHTML(slug)}" ${act.disabled?'disabled':''}>${escapeHTML(act.label)}</button><button class="outline-button" data-action="favorite" data-slug="${escapeHTML(slug)}">${saved(slug)?'♥ Saved':'♡ Save for later'}</button></div>${repo?`<a class="detail-repo" href="${escapeHTML(repo)}" target="_blank" rel="noopener noreferrer">View project repository ↗</a>`:''}`,true);
}
function confirmUninstall(slug){
  dialog(`<div class="dialog-header"><h2>Remove this plugin?</h2><button class="dialog-close" data-action="close" aria-label="Close">×</button></div><p class="modal-desc">Uninstall <strong>${escapeHTML(product(slug)?.name||slug)}</strong> from this PC? Close your DAW first. Your account, saved products and purchased licenses will stay intact.</p><div class="modal-actions"><button class="outline-button" data-action="close">Keep plugin</button><button class="action-button danger-action" data-action="confirm-uninstall" data-slug="${escapeHTML(slug)}">Uninstall</button></div>`);
}
function progressDialog(){
  if(!state.job)return;
  const p=product(state.job.slug),j=state.job;
  j.percent=Math.max(0,Math.min(100,Number(j.percent)||0));
  dialog(`<div class="dialog-header"><h2>Installing ${escapeHTML(p?.name||j.slug)}</h2><button class="dialog-close" data-action="close" aria-label="Close progress">×</button></div><p class="modal-desc">You can close this window while installation continues. Skelly Hub will keep tracking the download.</p><div class="progress-number" id="progress-number">${j.percent||0}%</div><div class="progress-track" role="progressbar" aria-label="Installation progress" aria-valuemin="0" aria-valuemax="100" aria-valuenow="${j.percent||0}"><div class="progress-fill" id="progress-fill" style="width:${j.percent||0}%"></div></div><div class="progress-info" id="progress-message">${escapeHTML(j.message||'Preparing')}</div><div class="version-chip">PACKAGE INTEGRITY + PATH SAFETY CHECKS</div>`,true);
}
function updateProgress(){
 if(!state.job)return;
 const chip=$('#job-status');chip.hidden=!busy();if(busy())chip.textContent=`↓ ${state.job.percent||0}% · Installing`;
 const n=$('#progress-number'),f=$('#progress-fill'),m=$('#progress-message'),track=$('.progress-track');
 if(n)n.textContent=`${state.job.percent||0}%`;
 if(f)f.style.width=`${Math.max(0,Math.min(100,state.job.percent||0))}%`;
 if(track)track.setAttribute('aria-valuenow',state.job.percent||0);
 if(m)m.textContent=state.job.message+(state.job.error?' · '+state.job.error:'');
}
async function pollInstall(){
 state.pollTimer=null;
 if(!state.job||!busy())return;
 try{
  const data=await api('/api/jobs?id='+encodeURIComponent(state.job.id));
  state.job={...data};state.pollingErrors=0;updateProgress();
  if(data.state==='completed'||data.state==='failed'){
    clearTimeout(state.pollTimer);state.pollTimer=null;
    const show=!!$('#progress-number');
    await refresh(true);
    if(show)updateProgress();
    toast(data.state==='completed'?`${product(data.slug)?.name||data.slug} installed. Rescan your DAW.`:`Installation failed: ${data.error||'Unknown error'}`,data.state==='failed');
  }
 }catch(err){
  state.pollingErrors++;
  if(state.pollingErrors>=4){clearTimeout(state.pollTimer);state.pollTimer=null;state.job={...state.job,state:'unverified',message:'Could not confirm installation status. Refresh your library.'};updateProgress();toast('Install status unverified. Please refresh the library.',true)}
 }
 if(busy()&&!state.pollTimer){
   // One request at a time, slow down when hidden and back off on transient errors.
   const delay=document.hidden?5000:Math.min(6000,Math.max(1100,1100*2**state.pollingErrors));
   state.pollTimer=setTimeout(pollInstall,delay);
 }
}
function startInstallPolling(){
 if(state.pollTimer)clearTimeout(state.pollTimer);
 state.pollingErrors=0;state.pollTimer=setTimeout(pollInstall,200);
}
async function install(slug){
 if(busy()){toast('Finish the current installation first');return}
 try{
  const started=await api('/api/install','POST',{slug});
  state.job={id:started.job_id,slug,state:'queued',percent:0,message:'Preparing installation'};
  render();progressDialog();
  startInstallPolling();
 }catch(err){toast(err.message,true)}
}
function trial(slug){
 if(!state.signedIn){authDialog();toast('Sign in first to start a trial');return}
 const p=product(slug);
 dialog(`<div class="dialog-header"><h2>Start your free trial?</h2><button class="dialog-close" data-action="close">×</button></div><p class="modal-desc">Try <strong>${escapeHTML(p?.name||slug)}</strong> for ${Number(p?.trial_days||0)} days. Your trial starts now, not when you open your DAW. It cannot be restarted and it <strong>will not charge you automatically</strong>.</p><div class="modal-actions"><button class="outline-button" data-action="close">Not yet</button><button class="action-button" data-action="confirm-trial" data-slug="${escapeHTML(slug)}">Start trial →</button></div>`);
}
async function buy(slug){
 if(!state.signedIn){authDialog();toast('Sign in first to purchase');return}
 try{
  const out=await api('/api/checkout','POST',{slug});const target=out.checkout_url||'';
  if(!target.startsWith('https://checkout.stripe.com/'))throw new Error('Unexpected checkout address');
  dialog(`<div class="dialog-header"><h2>Secure checkout</h2><button class="dialog-close" data-action="close">×</button></div><p class="modal-desc">You'll complete payment on Stripe in your browser. The license will only appear after the server confirms payment.</p><a class="action-button link-button" href="${escapeHTML(target)}" target="_blank" rel="noopener noreferrer">Continue to Stripe ↗</a><p class="hint">Return here and refresh after checkout.</p>`);
 }catch(err){toast(err.message,true)}
}
async function toggleFavorite(slug){
 if(!product(slug))return;
 try{
  const result=await api('/api/favorites','POST',{slug});state.favorites=result.favorites||[];
  const wasDialog=!$('#dialog-layer').hidden;
  // Avoid rebuilding every product card for one favorite. Preserve keyboard focus.
  if(state.page==='discover'){
    if(state.filter==='saved'){
      $('#product-results').innerHTML=productResults();
      document.querySelector('[data-filter="saved"]')?.focus();
    }else{
      document.querySelectorAll('.save-button').forEach(button=>{
        if(button.dataset.slug!==slug)return;
        const isSaved=saved(slug);
        button.classList.toggle('is-saved',isSaved);
        button.textContent=isSaved?'♥':'♡';
        button.setAttribute('aria-label',(isSaved?'Remove from saved':'Save for later')+': '+(product(slug)?.name||slug));
        button.setAttribute('title',isSaved?'Remove from saved':'Save for later');
      });
    }
  }else render();
  if(wasDialog)details(slug);
  toast(result.saved?'Saved to your list':'Removed from saved');
 }catch(err){toast('Could not save: '+err.message,true)}
}
// On-demand only: no background polling or additional CPU work while the
// Settings screen is open. The Go heap is not full Windows or Edge RAM usage.
async function healthCheck(){
 try{
  const data=await api('/api/diagnostics');
  const installed=Number(data.installed_count||0),missing=Number(data.missing_plugins||0);
  const busyNow=!!data.operation_active;
  const elapsed=Math.max(0,Number(data.uptime_seconds||0));
  const heap=Number(data.go_heap_mb||0);
  const procs=Number(data.go_goroutines||0);
  dialog(`<div class="dialog-header"><h2>SkellyHub health</h2><button class="dialog-close" data-action="close" aria-label="Close">×</button></div>
   <p class="modal-desc">Local checks for this Hub session. No personal account data is included.</p>
   <div class="health-status ${missing?'health-alert':''}" role="status">${missing?`${missing} installed ${missing===1?'plugin needs':'plugins need'} attention`:busyNow?'Plugin operation in progress':'Local records look healthy'}</div>
   <div class="health-metrics"><div><small>UPTIME</small><strong>${Math.floor(elapsed/60)}m ${elapsed%60}s</strong></div>
   <div><small>GO HEAP</small><strong>${heap.toFixed(1)} MB</strong></div>
   <div><small>GO ROUTINES</small><strong>${procs}</strong></div>
   <div><small>INSTALLED</small><strong>${installed}</strong></div></div>
   <p class="hint">Go heap is only part of memory usage. Actual total CPU and RAM, including the Edge window, must be measured on Windows.</p>
   <div class="modal-actions"><button class="outline-button" data-action="diagnostics">Copy detailed report</button><button class="action-button" data-action="close">Done</button></div>`,true);
 }catch(err){toast('Health check unavailable: '+err.message,true)}
}
const recoveryOutcomes={
 activation_succeeded:'Health check passed; version selected',
 activation_interrupted:'Activation interrupted',
 startup_timeout:'Startup timed out',
 activation_cancelled:'Activation cancelled',
 startup_version_mismatch:'Executable version did not match the package',
 startup_self_test_failed:'Startup self-test failed',
 startup_containment_failed:'Safe startup containment unavailable',
 startup_failed:'Startup failed',
 candidate_integrity:'Candidate package integrity check failed',
 authorization_recheck:'Release authorization could not be reconfirmed',
 baseline_integrity:'Previous package integrity check failed',
 selection_commit_failed:'Selection could not be saved'
};
function recoveryOutcome(code){return Object.prototype.hasOwnProperty.call(recoveryOutcomes,code)?recoveryOutcomes[code]:'Reason not recorded'}
let recoveryReportBusy=false;
async function viewRecoveryReport(){
 if(recoveryReportBusy)return;
 recoveryReportBusy=true;
 try{
  const d=await api('/api/recovery/report','POST',{});
  const statuses={
   not_configured:'Recovery trust is not provisioned in this build.',
   not_initialized:'No managed Hub version has been selected yet.',
   active_integrity_review_required:'Selected package requires integrity review.',
   interrupted_activation_pending:'An interrupted activation needs recovery.',
   previous_selection_retained:'Previous selection retained.',
   selected_version_verified:'Selected package integrity verified.'
  };
  const status=Object.prototype.hasOwnProperty.call(statuses,d.status)?statuses[d.status]:'Recovery status unavailable.';
  const s=d.selection, managed=d.schema==='skell-recovery-report-v1'&&s?.active;
  const row=(label,value)=>'<div><span>'+escapeHTML(label)+'</span><strong>'+escapeHTML(String(value))+'</strong></div>';
  const details=managed?'<div class="system-details">'+row('SELECTED VERSION',s.active.version)+row('PACKAGE INTEGRITY',d.active_integrity_verified===true?'Verified':'Review required')+(s.failed?row('FAILED VERSION',s.failed.version)+row('LAST FAILURE',recoveryOutcome(s.failure?.reason)):'')+(s.pending?row('PENDING VERSION',s.pending.version):'')+(s.reconstructed===true?row('SELECTED COPY','Verified reconstruction'):'')+(s.repair?row('REPAIR STATE',s.repair.phase==='verified'?'Verified':s.repair.phase==='pending'?'Interrupted or pending':'Failed — review required'):'')+'</div>':'';
  const actions={
   manual_review:'Review recovery evidence before changing anything.',
   prepare_reconstruction:'Prepare an exact reconstruction from the verified local archive.',
   review_rollback:'Review an authorized rollback to the verified previous version.',
   obtain_verified_package:'Obtain a verified replacement package; no local repair source passed.',
   recover_pending_selection:'Resolve the interrupted transaction; keep the selected version.',
   no_repair:'No package repair indicated by this inspection.',
   retain_selected_version:'Keep the selected version; do not retry the failed candidate.',
   compatibility_review:'Review startup compatibility; keep the selected version.',
   authorization_review:'Review release authorization; keep the selected version.',
   storage_review:'Review storage and journal persistence; keep the selected version.'
  };
  const advice=managed&&d.advice&&Object.prototype.hasOwnProperty.call(actions,d.advice.action)?'<h3>Recommended next action</h3><p class="modal-desc">'+escapeHTML(actions[d.advice.action])+'</p>'+ (Number.isInteger(d.advice.blocked_count)&&d.advice.blocked_count>0?'<p class="hint">'+escapeHTML(String(d.advice.blocked_count))+' failed candidate(s) blocked from automatic retry.</p>':''):'';
  const config=d.configuration_review===true?'<p class="hint">Settings recovery was recorded during this session. Review the saved recovery copy and connection settings separately.</p>':'';
  const history=managed&&Array.isArray(s.history)?s.history.slice(-8).reverse():[];
  const events=history.length?'<h3>Recent update outcomes</h3><div class="system-details">'+history.map(e=>row(e.active.version+' → '+e.candidate.version,recoveryOutcome(e.outcome))).join('')+'</div>':'';
  // Explicit copy via a readonly field, no clipboard/network side effect.
  const exportField=managed?'<details><summary>Review diagnostic export</summary><p class="hint">Local version identifiers, digests and failure categories. Copy only if you choose to share.</p><textarea aria-label="Recovery diagnostic export" class="input diagnostic-text" readonly>'+escapeHTML(JSON.stringify(d,null,2))+'</textarea></details>':'';
  dialog('<div class="dialog-header"><h2>Skell Recovery</h2><button class="dialog-close" data-action="close" aria-label="Close">×</button></div><p class="modal-desc" role="status">'+escapeHTML(status)+'</p>' +details+advice+config+events+exportField+'<p class="hint">Integrity inspection is not a normal application launch test. No repair or relaunch has been performed.</p>',true);
 }catch(err){toast('Recovery report unavailable: '+err.message,true)}
 finally{recoveryReportBusy=false}
}

async function diagnostics(){
 try{
  const data=await api('/api/diagnostics');const text=JSON.stringify(data,null,2);
  if(navigator.clipboard?.writeText){await navigator.clipboard.writeText(text);toast('Safe diagnostics copied to clipboard')}
  else{dialog(`<div class="dialog-header"><h2>Diagnostics</h2><button class="dialog-close" data-action="close">×</button></div><p class="modal-desc">Select and copy the following diagnostic summary. It does not include passwords or license tokens.</p><textarea class="input diagnostic-text" readonly>${escapeHTML(text)}</textarea>`,true)}
 }catch(err){toast('Diagnostics unavailable: '+err.message,true)}
}
async function onAction(action,slug){
  if(pageNames[action]){setPage(action);return}
  switch(action){
    case 'close':closeDialog();return;
    case 'quick4-rescan':{const n=await loadQuick4Artwork(true);toast(`${n} verified Quick4 screenshot${n===1?'':'s'} found`);return;}
    case 'refresh':await refresh();return;
    case 'clear-filters':state.filter='all';state.query='';render();return;
    case 'saved-page':state.filter='saved';state.query='';setPage('discover');return;
    case 'available-page':state.filter='available';state.query='';setPage('discover');return;
    case 'open-welcome':openWelcome();return;
    case 'shared-account':setPage('licenses');return;
    case 'shared-begin':await sharedAction('begin');return;
    case 'shared-complete':await sharedAction('complete');return;
    case 'shared-cancel':await sharedAction('cancel');return;
    case 'shared-logout':await sharedAction('logout');return;
    case 'shared-refresh':await refreshShared();render();return;
    case 'free-install':{if(busy()||state.sharedActivationBusy)return;const u=freeUpdateInfo(slug);if(!u||!['install','update','current'].includes(u.kind)){toast('Check the free catalog before installing',true);return}try{const started=await api('/api/shared/free-install','POST',{slug,version:u.version});state.job={id:started.job_id,slug,state:'queued',percent:0,message:'Preparing signed free installation'};render();progressDialog();startInstallPolling()}catch(err){toast(err.message,true)}return;}
    case 'shared-install':{if(busy()||state.sharedActivationBusy)return;const u=sharedUpdateInfo(slug);if(u.free||!state.sharedStatus?.native_activation||!['install','update','current'].includes(u.kind)){toast('Check the shared library before installing',true);return}const version=u.version;try{const started=await api('/api/shared/install','POST',{slug,version});state.job={id:started.job_id,slug,state:'queued',percent:0,message:'Preparing signed installation'};render();progressDialog();startInstallPolling()}catch(err){toast(err.message,true)}return;}
    case 'shared-activate':if(state.sharedActivationBusy||busy())return;state.sharedActivationBusy=true;render();try{await api('/api/shared/activate','POST',{slug});toast('Offline license verified for this PC');await refreshShared()}catch(err){toast(err.message,true)}finally{state.sharedActivationBusy=false;render()}return;
    case 'signin':authDialog();return;
    case 'create-account':authDialog('register');return;
    case 'details':details(slug);return;
    case 'favorite':await toggleFavorite(slug);return;
    case 'install':closeDialog();await install(slug);return;
    case 'installed':setPage('installed');return;
    case 'trial':trial(slug);return;
    case 'confirm-trial':try{await api('/api/trial','POST',{slug});closeDialog();await refresh(true);toast('Trial started');await install(slug)}catch(err){toast(err.message,true)}return;
    case 'buy':await buy(slug);return;
    case 'activate':try{const r=await api('/api/activate','POST',{slug});toast(r.message||'Activated for this PC');await refresh(true)}catch(err){toast(err.message,true)}return;
    case 'deactivate':try{await api('/api/deactivate','POST',{slug});toast('Device released');await refresh(true)}catch(err){toast(err.message,true)}return;
    case 'uninstall':confirmUninstall(slug);return;
    case 'confirm-uninstall':try{await api('/api/uninstall','POST',{slug});closeDialog();toast('Plugin uninstalled');await refresh(true)}catch(err){toast(err.message,true)}return;
    case 'logout':try{await api('/api/auth/logout','POST',{});toast('Signed out');await refresh(true)}catch(err){toast(err.message,true)}return;
    case 'recovery-report':await viewRecoveryReport();return;
    case 'diagnostics':await diagnostics();return;
    case 'health':await healthCheck();return;
    case 'job-status':progressDialog();return;
    case 'open-vst3':try{await api('/api/open-vst3-folder','POST',{});toast('Plugin folder opened')}catch(err){toast(err.message,true)}return;
    case 'copy-vst3':if(!state.vst3Path){toast('Plugin folder unavailable',true);return}try{await navigator.clipboard.writeText(state.vst3Path);toast('VST3 folder path copied')}catch{dialog(`<div class="dialog-header"><h2>VST3 folder</h2><button class="dialog-close" data-action="close">×</button></div><p class="modal-desc">Current managed installation destination:</p><textarea class="input diagnostic-text" readonly>${escapeHTML(state.vst3Path)}</textarea>`,true)}return;
    case 'quit':if(busy()){toast('Finish the current installation before closing Skelly Hub.',true);progressDialog();return}if(confirm('Close Skelly Hub?')){try{await api('/api/quit','POST',{})}catch(err){toast(err.message,true)}}return;
  }
}
document.addEventListener('click',event=>{
 const welcome=event.target.closest('[data-welcome]');if(welcome){welcomeAction(welcome.dataset.welcome);return}
 const nav=event.target.closest('[data-nav]');if(nav){setPage(nav.dataset.nav);return}
 const filter=event.target.closest('[data-filter]');if(filter){state.filter=filter.dataset.filter;render();return}
 const action=event.target.closest('[data-action]');if(action){onAction(action.dataset.action,action.dataset.slug);return}
 if(event.target.closest('#account-button,#top-account-btn')){state.signedIn?setPage('licenses'):authDialog();return}
 if(event.target.closest('#refresh-btn')){refresh();return}
 if(event.target.id==='dialog-layer')closeDialog();
});
let searchTimer=null;
document.addEventListener('input',event=>{
 if(event.target.id==='search-input'){
  state.query=event.target.value;
  // Debounce DOM rebuilding on fast typing and large future catalogs.
  if(searchTimer)clearTimeout(searchTimer);
  searchTimer=setTimeout(()=>{
    searchTimer=null;
    if(state.page==='discover'&&$('#product-results'))$('#product-results').innerHTML=productResults();
  },90);
 }
});
document.addEventListener('change',async event=>{
 if(event.target.id==='install-location-input'){
   const input=event.target,old=state.installLocation;input.disabled=true;
   try{const response=await api('/api/preferences','POST',{install_location:input.value});state.installLocation=response.install_location;state.vst3Path=response.vst3_path;toast('Plugin destination saved');render()}
   catch(err){state.installLocation=old;input.value=old;toast(err.message,true)}
   finally{input.disabled=false}
 }
 if(event.target.id==='update-notifications-input'){
   const input=event.target,old=state.updateNotifications;input.disabled=true;
   try{
    const result=await api('/api/preferences','POST',{update_notifications:input.checked});
    state.updateNotifications=!!result.update_notifications;
    state.updateAttemptAt=0;state.updateNoticeKey='';
    toast(state.updateNotifications?'Update notifications enabled':'Update notifications disabled');
    if(state.updateNotifications)void maybeNotifyUpdates();
   }catch(err){state.updateNotifications=old;input.checked=old;toast(err.message,true)}
   finally{input.disabled=false}
 }
 if(event.target.id==='show-welcome-input'){
   const input=event.target,old=state.showWelcome;input.disabled=true;
   state.showWelcome=input.checked;
   try{await api('/api/preferences','POST',{show_welcome:state.showWelcome});toast(state.showWelcome?'Welcome will appear on startup':'Future launches will open directly in Hub')}
   catch(err){state.showWelcome=old;input.checked=old;toast(err.message,true)}
   finally{input.disabled=false}
 }
 if(event.target.id==='sort-input'){state.sort=event.target.value;$('#product-results').innerHTML=productResults()}
 if(event.target.id==='low-power-input'){
   const input=event.target, old=state.lowPower;
   input.disabled=true;state.lowPower=input.checked;setPowerMode();
   try{await api('/api/preferences','POST',{low_power:input.checked});toast('Low-power preference saved')}
   catch(err){state.lowPower=old;input.checked=old;setPowerMode();toast(err.message,true)}
   finally{input.disabled=false}
 }
 if(event.target.id==='compact-ui-input'){
   const input=event.target, old=state.uiScale;
   input.disabled=true;state.uiScale=input.checked?85:100;applyUIScale();
   try{await api('/api/preferences','POST',{ui_scale:state.uiScale});toast(`Interface set to ${state.uiScale}%`)}
   catch(err){state.uiScale=old;input.checked=old===85;applyUIScale();toast(err.message,true)}
   finally{input.disabled=false}
 }
});
document.addEventListener('keydown',event=>{
 if(welcomeVisible()){
  if(event.key==='Escape'){event.preventDefault();if(state.welcomeMode==='intro')enterHub(state.welcomeReturnPage);else openWelcome();return}
  if(event.key==='Tab'){
   const focusables=[...$('#welcome-screen').querySelectorAll('button:not(:disabled), input:not(:disabled)')].filter(el=>el.getClientRects().length);
   if(focusables.length){const first=focusables[0],last=focusables[focusables.length-1];if(event.shiftKey&&document.activeElement===first){event.preventDefault();last.focus()}else if(!event.shiftKey&&document.activeElement===last){event.preventDefault();first.focus()}}
  }
  return;
 }
 if(!$('#dialog-layer').hidden){
  if(event.key==='Escape'){event.preventDefault();closeDialog();return}
  if(event.key==='Tab'){
   const focusables=[...$('#dialog-layer').querySelectorAll('a[href],button:not(:disabled),input:not(:disabled),select:not(:disabled),textarea:not(:disabled),[tabindex]:not([tabindex="-1"])')]
     .filter(el=>el.getClientRects().length);
   if(focusables.length){
    const first=focusables[0],last=focusables[focusables.length-1];
    if(event.shiftKey&&(document.activeElement===first||!$('#dialog-layer').contains(document.activeElement))){event.preventDefault();last.focus()}
    else if(!event.shiftKey&&(document.activeElement===last||!$('#dialog-layer').contains(document.activeElement))){event.preventDefault();first.focus()}
   } else {event.preventDefault()}
  }
  // Hub search shortcuts and page navigation must not interrupt an open dialog.
  return;
 }
 const isEditing=/^(INPUT|TEXTAREA|SELECT)$/.test(event.target.tagName)||event.target.isContentEditable;
 if(!isEditing&&(event.key==='/'||(event.key.toLowerCase()==='k'&&(event.metaKey||event.ctrlKey)))){
  event.preventDefault();if(state.page!=='discover')setPage('discover');$('#search-input')?.focus();
 }
});
document.addEventListener('submit',async event=>{
 event.preventDefault();const form=event.target;if(form.dataset.submitting==='yes')return;form.dataset.submitting='yes';
 const submitButton=form.querySelector('button[type=submit]');if(submitButton)submitButton.disabled=true;
 const values=new FormData(form);
 try{
 if(form.id==='settings-form'){
  try{await api('/api/settings','POST',{api_url:String(values.get('api_url')||'').trim()});toast('Connection preference saved');await refresh(true)}catch(err){toast(err.message,true)}
 }
 if(form.id==='welcome-auth-form'){
  const mode=form.dataset.mode, feedback=$('#welcome-form-feedback');
  try{
   const reply=await api('/api/auth/'+mode,'POST',{email:String(values.get('email')||'').trim(),password:String(values.get('password')||'')});
   if(mode==='register'){
    openWelcome('login');const label=$('#welcome-form-feedback');if(label){label.textContent='Account created. Please sign in.';label.classList.add('success')}
   }else{
    state.email=reply.email||String(values.get('email')||'');state.signedIn=true;
    await refresh(true);await enterHub('licenses');toast('Welcome back!');
   }
  }catch(err){if(feedback){feedback.textContent=err.message;feedback.classList.remove('success')}else toast(err.message,true)}
 }
 if(form.id==='auth-form'){
  const mode=form.dataset.mode;try{
   const reply=await api('/api/auth/'+mode,'POST',{email:String(values.get('email')||'').trim(),password:String(values.get('password')||'')});
   closeDialog();if(mode==='register'){toast('Account created — now sign in');authDialog('login')}
   else{toast('Signed in as '+reply.email);await refresh(true)}
  }catch(err){toast(err.message,true)}
 }
 if(form.id==='redeem-form'){
  try{const reply=await api('/api/redeem','POST',{code:String(values.get('code')||'').trim()});form.reset();toast(`License added: ${reply.slug}`);await refresh(true)}catch(err){toast(err.message,true)}
 }
 }finally{form.dataset.submitting='no';if(submitButton&&submitButton.isConnected)submitButton.disabled=false}
});
boot();
