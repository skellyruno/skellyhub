"""Optional Chromium UI smoke test for the embedded Hub frontend.

Requires `pip install playwright` and a working Chromium executable. Uses a
mock catalog only; does not imply any real Skelly product has been released.
"""
from pathlib import Path
import json
import os

from playwright.sync_api import sync_playwright

ROOT = Path(__file__).resolve().parent.parent
INDEX = (ROOT / 'hub/ui/index.html').read_text(encoding="utf-8").replace('<head>', '<head><base href="http://hub.test/">').replace(
    '<link rel="stylesheet" href="/ui/style.css">', ''
).replace('<script src="/ui/app.js" defer></script>', '')
STYLE = (ROOT / 'hub/ui/style.css').read_text(encoding="utf-8")
SCRIPT = (ROOT / 'hub/ui/app.js').read_text(encoding="utf-8")
PRODUCTS = json.loads((ROOT / 'hub/ui/catalog.json').read_text(encoding="utf-8"))['products']
MOCK = r'''({products,welcomeSeen=true,showWelcome=false,configured=false,recovered=false}) => {
 const favorites=[]; const state={api_url:configured?'http://127.0.0.1:8765':'',email:'',signed_in:false,installed:{},favorites,low_power:false,ui_scale:85,vst3_path:'C:\\Program Files\\Common Files\\VST3',install_location:'system',welcome_seen:welcomeSeen,show_welcome:showWelcome,startup_warning:recovered?'Old settings were backed up. Review your connection and installed plugins.':''};
 window.__hubMockState=state;
 const ok=(data,status=200)=>({ok:status<400,status,json:async()=>data});
 window.fetch=async(path,options={})=>{
  if(path==='/api/boot')return ok({csrf:'ui-test-token',version:'0.12.1-dev',release_trust:'legacy-development'});
  if(path==='/api/state')return ok(state);
  if(path==='/api/activity')return ok({jobs:[]});
  if(path==='/api/preferences'){Object.assign(state,JSON.parse(options.body));return ok({low_power:state.low_power,ui_scale:state.ui_scale,welcome_seen:state.welcome_seen,show_welcome:state.show_welcome,install_location:state.install_location,vst3_path:state.install_location==='system'?'C:\\Program Files\\Common Files\\VST3':'C:\\Users\\Test\\VST3'});}
  if(path==='/api/catalog'||path==='/ui/catalog.json')return ok({source:'offline',products});
  if(path==='/api/auth/login'){state.signed_in=true;state.email=JSON.parse(options.body).email;return ok({email:state.email});}
  if(path==='/api/auth/register')return ok({email:JSON.parse(options.body).email});
  if(path==='/api/quick4')return ok({artwork:{},count:0});
  if(path==='/api/recovery/report'){
   if(options.method!=='POST'||options.headers['X-Skelly-Hub-Token']!=='ui-test-token')return ok({error:'missing token'},403);
   return ok({schema:'skell-recovery-report-v1',status:'previous_selection_retained',active_integrity_verified:true,observed_at:100,advice:{action:'retain_selected_version',basis:'failed_candidate_active_verified',blocked_count:1,automatic_execution:false},configuration_review:true,selection:{active:{version:'1.0.0',sha256:'a'.repeat(64)},failed:{version:'2.0.0',sha256:'b'.repeat(64)},failure:{reason:'startup_timeout',at:99},history:[{active:{version:'1.0.0',sha256:'a'.repeat(64)},candidate:{version:'2.0.0',sha256:'b'.repeat(64)},outcome:'startup_timeout',at:99}]}});
  }
  if(path==='/api/diagnostics')return ok({hub_version:'0.12.1-dev',release_trust:'legacy-development',platform:'windows/amd64',server_configured:false,signed_in:false,installed_count:0,installed:[],missing_plugins:0,operation_active:false,uptime_seconds:93,go_heap_mb:4.1,go_goroutines:8});
  if(path==='/api/favorites'){
   const slug=JSON.parse(options.body).slug; const index=favorites.indexOf(slug);
   if(index>=0)favorites.splice(index,1);else favorites.push(slug);
   return ok({favorites:favorites.slice(),saved:index<0});
  }
  if(path==='/api/ping')return ok({ok:true});
  return ok({error:'Unexpected test request'},400);
 };
}'''


def prepare(browser, width, height, welcome_seen=True, show_welcome=False, configured=False, recovered=False):
    page=browser.new_page(viewport={'width':width,'height':height})
    errors=[]
    page.on('pageerror', lambda error: errors.append(str(error)))
    # The test uses inline HTML/CSS but serves the shipped image assets unchanged.
    # A missing image must not silently appear as a successful UI smoke test.
    def serve_asset(route):
        name=route.request.url.rsplit('/',1)[-1]
        asset=ROOT/'hub/ui'/name
        if asset.exists() and name in ('skelly-skull.png','skelly-radar.png'):
            route.fulfill(status=200,content_type='image/png',body=asset.read_bytes())
        else:
            route.abort()
    page.route('http://hub.test/ui/*',serve_asset)
    # Test-only image payload exercises layout; this is NOT captured or distributed as plugin artwork.
    page.route('http://hub.test/api/quick4/art/*',lambda route: route.fulfill(status=200,content_type='image/png',body=(ROOT/'hub/ui/skelly-skull.png').read_bytes()))
    page.set_content(INDEX)
    page.add_style_tag(content=STYLE)
    page.evaluate(MOCK,dict(products=PRODUCTS,welcomeSeen=welcome_seen,showWelcome=show_welcome,configured=configured,recovered=recovered))
    page.add_script_tag(content=SCRIPT)
    if not welcome_seen or show_welcome:
        page.locator('#welcome-screen:visible').wait_for()
    else:
        page.locator('.hero h1').wait_for()
    return page,errors


def main():
    options={'headless':True}
    if os.environ.get('CHROMIUM_PATH'):
        options['executable_path']=os.environ['CHROMIUM_PATH']
    with sync_playwright() as p:
        browser=p.chromium.launch(**options)
        desktop, errors=prepare(browser,1440,900)
        assert 'EVERYTHING SKELLY' in desktop.locator('h1').inner_text()
        desktop.wait_for_function("document.querySelector('.radar-image').complete && document.querySelector('.radar-image').naturalWidth > 0")
        assert desktop.locator('.radar-image').get_attribute('src')=='/ui/skelly-radar.png'
        assert desktop.locator('.brand-mark img').evaluate('(el) => el.complete && el.naturalWidth > 0')
        assert desktop.locator('.welcome-icon img').evaluate('(el) => el.complete && el.naturalWidth > 0')
        assert desktop.locator('.radar-sweep').count()==1
        # Animations must stop in Eco mode and when OS requests reduced motion.
        assert desktop.locator('.radar-sweep').evaluate('(el)=>getComputedStyle(el).animationName')=='skelly-sweep'

        colors=desktop.evaluate('''() => ({
          background:getComputedStyle(document.body).backgroundColor,
          white:getComputedStyle(document.body).color,
          green:getComputedStyle(document.documentElement).getPropertyValue('--lime').trim(),
          red:getComputedStyle(document.documentElement).getPropertyValue('--red').trim(),
          gold:getComputedStyle(document.documentElement).getPropertyValue('--gold').trim(),
          card:getComputedStyle(document.querySelector('.stat')).backgroundColor,
        })''')
        assert colors['background']=='rgb(6, 8, 6)', colors
        assert colors['green']=='#a3ff45' and colors['white']=='rgb(244, 246, 243)', colors
        assert colors['red']=='#ff987b' and colors['gold']=='#efbf7c', colors
        assert colors['card']!='rgb(0, 0, 0)', 'Panels should remain distinct from the base'
        assert 'WINDOWS' not in desktop.locator('.topbar').inner_text()
        assert 'VST3' not in desktop.locator('.workspace-pulse').inner_text()
        desktop.screenshot(path=str(ROOT/'screenshot_desktop.png'))
        assert desktop.locator('.spotlight').count()==4
        desktop.locator('[data-nav=discover]').click()
        assert desktop.locator('.quick4-art').count()==0, 'Do not fabricate Quick4 artwork when no verified captures exist'
        assert desktop.locator('.product-card').count()==len(PRODUCTS)
        desktop.screenshot(path=str(ROOT/'screenshot_discover.png'))
        # Simulate a verified metadata response and check rendering, not screenshot provenance
        # (native provenance and real PNG contents are independently checked by Go tests).
        desktop.evaluate("state.artworks={'skellytune-mini':{source_commit:'"+'a'*40+"',scene:'test.png',width:128,height:96}};render()")
        assert desktop.locator('.quick4-card').count()==1
        assert 'ACTUAL PLUGIN UI' in desktop.locator('.quick4-card').text_content()
        desktop.wait_for_function("document.querySelector('.quick4-card img').complete && document.querySelector('.quick4-card img').naturalWidth > 0")
        desktop.locator('.quick4-card').first.scroll_into_view_if_needed()
        assert desktop.locator('.quick4-card').first.bounding_box()['width']>200
        desktop.evaluate('state.artworks={};render()')

        desktop.locator('#search-input').fill('SkellyTune')
        desktop.wait_for_function("document.querySelectorAll('.product-card').length === 1")
        desktop.locator('#search-input').focus()
        desktop.evaluate('render()')
        assert desktop.locator('#search-input').evaluate('(el)=>document.activeElement===el'), 'Refresh should preserve search focus'
        assert desktop.locator('#search-input').input_value()=='SkellyTune', 'Refresh should preserve search query'
        desktop.locator('.save-button').click()
        assert desktop.locator('.save-button.is-saved').count()==1
        assert desktop.locator('.save-button.is-saved').evaluate('(el) => document.activeElement === el'), 'Favorite click should preserve keyboard focus'
        assert desktop.locator('.product-card').count()==1, 'Saving should not reset the active search'
        desktop.locator('[data-filter=saved]').click()
        assert desktop.locator('.product-card').count()==1
        desktop.locator('.more-button').click()
        assert desktop.locator('.note-panel').count()==1  # No release means preview
        # Dialog tab order stays inside the dialog, including Shift+Tab wrap.
        desktop.locator('.dialog-close').focus()
        desktop.keyboard.press('Shift+Tab')
        assert desktop.evaluate('document.querySelector("#dialog-layer").contains(document.activeElement)'), 'Focus escaped the open dialog'
        desktop.keyboard.press('Tab')
        assert desktop.evaluate('document.querySelector("#dialog-layer").contains(document.activeElement)'), 'Dialog tab wrap failed'
        desktop.keyboard.press('Escape')
        assert desktop.locator('#dialog-layer').is_hidden()
        desktop.locator('#top-account-btn').click()
        assert desktop.locator('#auth-password').get_attribute('minlength') is None, 'Login must not require the create-account minimum length'
        assert 'AT LEAST 12 CHARACTERS' not in desktop.locator('#auth-form').inner_text()
        desktop.locator('.modal-switch').click()
        assert desktop.locator('#auth-password').get_attribute('minlength') == '12', 'Registration must keep the minimum length'
        desktop.keyboard.press('Escape')
        desktop.locator('[data-nav=settings]').click()
        assert desktop.locator('.settings-tools').count()==1
        assert 'Legacy QA' in desktop.locator('.system-details').inner_text()
        assert '0.12.1-dev' in desktop.locator('.system-details').inner_text()
        assert desktop.locator('.footer-muted').inner_text()=='· HUB BUILD 0.12.1-dev'
        desktop.locator('#toast-layer .toast').first.wait_for(state='detached',timeout=7000) if desktop.locator('#toast-layer .toast').count() else None
        desktop.mouse.move(1100,140)
        desktop.screenshot(path=str(ROOT/'screenshot_release_trust.png'))
        assert desktop.locator('#install-location-input').input_value()=='system'
        assert 'FL Studio compatible' in desktop.locator('#install-location-input').inner_text()
        desktop.locator('#install-location-input').select_option('user')
        assert desktop.evaluate("window.__hubMockState.install_location === 'user'")
        assert 'Test\\VST3' in desktop.locator('.system-details').inner_text()
        desktop.locator('#install-location-input').select_option('system')
        assert desktop.evaluate("window.__hubMockState.install_location === 'system'")
        assert 'Common Files' in desktop.locator('.system-details').inner_text()
        assert desktop.locator('.quick4-settings-status').count()==1
        assert '0 verified local screenshots' in desktop.locator('.quick4-settings-status').inner_text()
        desktop.locator('[data-action=quick4-rescan]').click()
        assert desktop.locator('.quick4-art').count()==0, 'A rescan with no real captures must not generate fake screenshots'
        desktop.locator('[data-action=recovery-report]').click()
        assert desktop.locator('.dialog h2').inner_text() == 'Skell Recovery'
        assert 'Previous selection retained' in desktop.locator('.dialog [role=status]').inner_text()
        assert 'Startup timed out' in desktop.locator('.dialog .system-details').first.inner_text()
        assert 'Recent update outcomes' in desktop.locator('.dialog').inner_text()
        assert 'do not retry the failed candidate' in desktop.locator('.dialog').inner_text()
        assert 'Settings recovery was recorded' in desktop.locator('.dialog').inner_text()
        desktop.screenshot(path=str(ROOT/'screenshot_recovery_fixture.png'))
        desktop.locator('.dialog details summary').click()
        assert 'startup_timeout' in desktop.locator('[aria-label="Recovery diagnostic export"]').input_value()
        desktop.locator('.dialog [data-action=close]').click()
        desktop.locator('[data-action=health]').click()
        assert desktop.locator('.dialog h2').inner_text() == 'SkellyHub health'
        assert '1m 33s' in desktop.locator('.health-metrics').inner_text()
        assert 'GO HEAP' in desktop.locator('.health-metrics').inner_text()
        desktop.screenshot(path=str(ROOT/'screenshot_health.png'))
        desktop.locator('[data-action=close]').last.click()
        desktop.locator('#low-power-input').locator('..').click()
        assert desktop.locator('html.eco-mode').count()==1
        desktop.locator('[data-nav=home]').click()
        assert desktop.locator('.radar-sweep').evaluate('(el)=>getComputedStyle(el).animationName')=='none'
        desktop.locator('[data-nav=settings]').click()
        desktop.locator('#low-power-input').locator('..').click()
        assert desktop.locator('html.eco-mode').count()==0
        desktop.locator('[data-nav=home]').click()
        assert desktop.locator('.radar-sweep').evaluate('(el)=>getComputedStyle(el).animationName')=='skelly-sweep'
        desktop.locator('[data-nav=settings]').click()
        assert desktop.locator('body.compact-ui').count()==1
        desktop.locator('#compact-ui-input').locator('..').click()
        assert desktop.locator('body.compact-ui').count()==0
        desktop.locator('#compact-ui-input').locator('..').click()
        assert desktop.locator('body.compact-ui').count()==1
        desktop.locator('[data-nav=help]').click()
        assert desktop.locator('.help-faq details').count()>=4
        assert not errors, errors
        compact,compact_errors=prepare(browser,1088,723)
        assert compact.locator('body.compact-ui').count()==1
        assert compact.evaluate('document.documentElement.scrollWidth <= innerWidth'), 'Compact layout overflows horizontally'
        dims=compact.evaluate('''() => ({sidebar:document.querySelector('.sidebar').getBoundingClientRect().height, scale:getComputedStyle(document.body).zoom})''')
        assert abs(dims['sidebar']-723)<3, dims
        assert abs(float(dims['scale'])-0.85)<0.005, dims
        compact.locator('[data-nav=settings]').click()
        compact.locator('#compact-ui-input').locator('..').click()
        assert compact.evaluate('document.documentElement.scrollWidth <= innerWidth'), 'Full-sized layout overflows'
        compact.screenshot(path=str(ROOT/'screenshot_compact_settings.png'))
        assert not compact_errors, compact_errors
        mobile_reduced=browser.new_context(viewport={'width':1088,'height':723},reduced_motion='reduce')
        reduced_page=mobile_reduced.new_page()
        reduced_page.route('http://hub.test/ui/*',lambda route: route.fulfill(content_type='image/png',body=(ROOT/'hub/ui'/route.request.url.rsplit('/',1)[-1]).read_bytes()))
        reduced_page.set_content(INDEX)
        reduced_page.add_style_tag(content=STYLE)
        reduced_page.evaluate(MOCK,dict(products=PRODUCTS,welcomeSeen=True,showWelcome=False,configured=False))
        reduced_page.add_script_tag(content=SCRIPT)
        reduced_page.locator('.radar-sweep').wait_for()
        assert reduced_page.locator('.radar-sweep').evaluate('(el)=>getComputedStyle(el).animationName')=='none'
        mobile_reduced.close()
        phone,phone_errors=prepare(browser,390,844)
        assert not phone.evaluate('document.documentElement.scrollWidth > innerWidth')
        assert phone.locator('.nav-button:visible').count()==6
        assert not phone_errors,phone_errors
        # First-run welcome: visually present, keyboard-accessible and not a login wall.
        welcome, welcome_errors = prepare(browser,1088,723,welcome_seen=False)
        assert 'Your plugin universe' in welcome.locator('.welcome-tagline').inner_text()
        assert welcome.locator('#welcome-screen:visible').count() == 1
        welcome.wait_for_function("document.querySelector('.welcome-mark img').complete && document.querySelector('.welcome-mark img').naturalWidth > 0")
        assert welcome.locator('#welcome-primary').inner_text().lower().startswith('sign in')
        assert 'WINDOWS' not in welcome.locator('.welcome-bottom').inner_text()
        assert 'VST3' not in welcome.locator('.welcome-bottom').inner_text()
        assert welcome.evaluate('document.documentElement.scrollWidth<=innerWidth')
        assert welcome.locator('.welcome-build').inner_text()=='HUB / 0.12.1-dev'
        welcome.screenshot(path=str(ROOT/'screenshot_welcome.png'))
        welcome.locator('[data-welcome=signin]').click()
        assert 'Configure server' in welcome.locator('.welcome-copy').inner_text()
        welcome.locator('[data-welcome=back]').click()
        welcome.locator('[data-welcome=continue]').click()
        assert welcome.locator('#welcome-screen').is_hidden()
        assert welcome.evaluate('window.__hubMockState.welcome_seen === true')
        assert welcome.locator('.hero h1').is_visible()
        welcome.locator('[data-nav=settings]').click()
        welcome.locator('#show-welcome-input').locator('..').click()
        assert welcome.evaluate('window.__hubMockState.show_welcome === true')
        welcome.locator('[data-action=open-welcome]').click()
        assert welcome.locator('#welcome-screen:visible').count()==1
        welcome.locator('[data-welcome=settings]').click()
        assert welcome.locator('#welcome-screen').is_hidden()
        assert welcome.locator('#settings-form').is_visible()
        assert not welcome_errors, welcome_errors
        # A returning user can opt to show it again on each launch.
        returning, returning_errors=prepare(browser,1088,723,welcome_seen=True,show_welcome=True)
        assert returning.locator('#welcome-screen:visible').count()==1
        returning.keyboard.press('Escape')
        assert returning.locator('#welcome-screen').is_hidden()
        assert not returning_errors,returning_errors
        # The welcome login form must use the real account endpoints, then enter Hub.
        account, account_errors=prepare(browser,1088,723,welcome_seen=False,configured=True)
        account.locator('[data-welcome=signin]').click()
        assert account.locator('#welcome-auth-password').get_attribute('minlength') is None, 'Existing sign-in must not impose registration length rules'
        assert 'AT LEAST 12' not in account.locator('.welcome-auth-form').inner_text()
        account.screenshot(path=str(ROOT/'screenshot_welcome_signin.png'))
        account.locator('#welcome-auth-email').fill('tester@example.com')
        account.locator('#welcome-auth-password').fill('example-strong-password')
        account.locator('#welcome-auth-form button[type=submit]').click()
        account.locator('#welcome-screen').wait_for(state='hidden')
        assert account.locator('.page-header h1').inner_text().strip().lower().startswith('your licenses') or account.locator('#crumb-page').inner_text()=='LICENSES'
        assert account.evaluate('window.__hubMockState.signed_in === true')
        assert not account_errors,account_errors
        registration,registration_errors=prepare(browser,1088,723,welcome_seen=False,configured=True)
        registration.locator('[data-welcome=signin]').click()
        registration.locator('[data-welcome=register]').click()
        assert registration.locator('#welcome-auth-password').get_attribute('minlength')=='12'
        assert not registration_errors,registration_errors
        # Narrow layouts should not crop a modal or introduce sideways scrolling.
        narrow,narrow_errors=prepare(browser,390,844,welcome_seen=False)
        assert not narrow.evaluate('document.documentElement.scrollWidth > innerWidth')
        assert narrow.locator('.welcome-primary').is_visible()
        narrow.screenshot(path=str(ROOT/'screenshot_welcome_mobile.png'))
        assert not narrow_errors,narrow_errors
        recovery,recovery_errors=prepare(browser,1088,723,recovered=True)
        assert recovery.locator('.recovery-banner').is_visible()
        assert 'Settings recovered' in recovery.locator('.recovery-banner').inner_text()
        recovery.locator('.recovery-banner [data-action=settings]').click()
        assert recovery.locator('h1').first.inner_text()=='Make it yours.'
        assert recovery.locator('.recovery-banner').is_visible()
        assert not recovery_errors,recovery_errors

        # Shared-mode first-run entry must never offer legacy passwords.
        shared,shared_errors=prepare(browser,1088,723,welcome_seen=False)
        shared.evaluate("""() => {
          state.sharedEnabled=true;
          state.apiURL='https://account.example.com';
          state.sharedStatus={enabled:true,signed_in:false,pending:false,native_activation:true};
          const prior=window.fetch;
          window.fetch=async(path,opts={})=>{
            const ok=data=>({ok:true,status:200,json:async()=>data});
            if(path==='/api/shared/status')return ok(state.sharedStatus);
            if(path==='/api/shared/library')return ok({schema:'skelly-hub-library-v1',founder:true,available_credit_cents:1275,pending_credit_cents:250,reserved_credit_cents:0,referral_code:'fixture-code',products:[{slug:'paid',name:'Synthetic paid edition',tier:'paid',owned:true,devices:[],device_limit:2,release_versions:['1.2.3','1.10.0']},{slug:'free',name:'Synthetic free edition',tier:'free',owned:false,devices:[],device_limit:0,release_versions:[]}]});
            if(path==='/api/shared/begin')return ok({enabled:true,signed_in:false,pending:true,native_activation:true,code:'ABCDEF12',approval_url:'https://account.example.com/hub/approve#'+'a'.repeat(64)});
            if(path==='/api/shared/complete')return ok({enabled:true,signed_in:true,pending:false,native_activation:true});
            if(path==='/api/shared/activate'){window.__activation=JSON.parse(opts.body);return ok({activated:true});}
            return prior(path,opts);
          };
          renderWelcome();
        }""")
        shared.locator('[data-welcome=signin]').click()
        shared.locator('.shared-products').wait_for(state='hidden')
        assert shared.locator('#welcome-auth-form').count()==0
        shared.locator('[data-action=shared-begin]').click()
        shared.locator('.shared-code').wait_for()
        assert shared.locator('.shared-code').inner_text()=='ABCDEF12'
        shared.screenshot(path=str(ROOT/'screenshot_shared_pairing_fixture.png'))
        shared.locator('[data-action=shared-complete]').click()
        shared.locator('.shared-products').wait_for()
        assert shared.locator('[data-action=shared-install]').count()==1
        assert '1.10.0' in shared.locator('[data-action=shared-install]').inner_text()
        assert shared.locator('[data-action=shared-activate]').count()==1
        shared.locator('[data-action=shared-activate]').click()
        shared.wait_for_function("window.__activation?.slug==='paid'")
        shared.wait_for_function("state.sharedActivationBusy===false")
        # A receipt older than the release gets an update; a newer or ambiguous
        # receipt must never get a downgrade/reinstall action.
        shared.evaluate("""() => {
          state.installed.paid={slug:'paid',version:'1.2.3',path:'Fixture.vst3'};
          render();
        }""")
        assert shared.evaluate('updateCount()')==1
        assert 'Update to 1.10.0' in shared.locator('[data-action=shared-install]').inner_text()
        shared.evaluate("state.installed.paid.version='2.0.0';render()")
        assert shared.evaluate('updateCount()')==0
        assert shared.locator('[data-action=shared-install]').count()==0
        shared.evaluate("state.installed.paid.version='legacy';render()")
        assert shared.locator('[data-action=shared-install]').count()==0
        shared.evaluate("state.installed.paid.version='1.10.0';render()")
        assert 'Reinstall' in shared.locator('[data-action=shared-install]').inner_text()
        shared.evaluate("state.installed.paid.version='1.2.3';setPage('installed')")
        assert shared.locator('[data-action=shared-install]').count()==1
        assert 'Update to 1.10.0' in shared.locator('[data-action=shared-install]').inner_text()
        shared.evaluate("state.sharedCheckedAt=0;render()")
        assert shared.locator('[data-action=shared-install]').count()==0
        shared.evaluate("state.sharedCheckedAt=Date.now();setPage('licenses')")
        shared.screenshot(path=str(ROOT/'screenshot_shared_updates_fixture.png'))
        shared.evaluate("""() => {
          state.updateNotifications=true;state.updateAttemptAt=0;
          window.__notificationFetches=0;
          const prior=window.fetch;
          window.fetch=async(path,opts={})=>{
            if(path==='/api/shared/library')window.__notificationFetches++;
            return prior(path,opts);
          };
        }""")
        shared.evaluate("maybeNotifyUpdates()")
        shared.wait_for_function("state.updateChecking===false && window.__notificationFetches===1")
        assert shared.evaluate("state.updateNoticeKey")== 'paid:1.10.0'
        shared.evaluate("maybeNotifyUpdates()")
        assert shared.evaluate("window.__notificationFetches")==1
        shared.evaluate("state.updateNotifications=false;state.updateAttemptAt=0;maybeNotifyUpdates()")
        assert shared.evaluate("window.__notificationFetches")==1
        shared.screenshot(path=str(ROOT/'screenshot_shared_library_fixture.png'))
        shared.set_viewport_size({'width':390,'height':844})
        assert shared.evaluate('document.documentElement.scrollWidth<=innerWidth')
        shared.screenshot(path=str(ROOT/'screenshot_shared_library_mobile_fixture.png'))
        # Account-free catalog remains usable when no paid account exists.
        shared.evaluate("""async () => {
          state.sharedStatus={enabled:true,signed_in:false,pending:false,native_activation:false,free_delivery:true};
          const prior=window.fetch;
          window.fetch=async(path,opts={})=>{
            if(path==='/api/shared/free-catalog')return {ok:true,status:200,json:async()=>({releases:[{slug:'free',name:'Synthetic free edition',version:'1.2.3'},{slug:'free',name:'Synthetic free edition',version:'1.10.0'}]})};
            return prior(path,opts);
          };
          await refreshShared();setPage('discover');
        }""")
        assert shared.locator('[data-action=free-install]').count()==1
        assert '1.10.0' in shared.locator('[data-action=free-install]').inner_text()
        assert shared.locator('[data-action=shared-install]').count()==0
        shared.screenshot(path=str(ROOT/'screenshot_free_delivery_mobile_fixture.png'))
        shared.evaluate("state.installed.free={slug:'free',version:'2.0.0'};render()")
        assert shared.locator('[data-action=free-install]').count()==0
        shared.evaluate("delete state.installed.free;state.freeCheckedAt=0;render()")
        assert shared.locator('[data-action=free-install]').count()==0
        assert not shared_errors,shared_errors
        browser.close()
    print('UI SMOKE PASS: catalog, search, preferences, 85% scale, first-run welcome, offline bypass, persistent option, login flow, recovery notice, mobile')

if __name__=='__main__':
    main()
