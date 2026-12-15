"""Exercise Hub -> API -> trial/license -> ZIP -> VST3 install without real plugin binaries.

Run from the project root: python tests/integration_smoke.py
"""
from pathlib import Path
import hashlib
import io
import os
import subprocess
import sys
import tempfile
import time
import zipfile

import httpx

PROJECT = Path(__file__).resolve().parents[1]


def check(ok, message):
    if not ok:
        raise AssertionError(message)


def wait_api(url, timeout=15):
    deadline = time.time() + timeout
    while time.time() < deadline:
        try:
            with httpx.Client(timeout=1) as c:
                if c.get(url + '/v1/health').status_code == 200:
                    return
        except httpx.RequestError:
            time.sleep(.15)
    raise RuntimeError('test API never started')


def make_zip(file_path, plugin_name):
    with zipfile.ZipFile(file_path, 'w') as z:
        z.writestr(f'{plugin_name}.vst3/Contents/x86_64-win/{plugin_name}.vst3', b'SKELLY TEST FIXTURE ONLY')
    return hashlib.sha256(file_path.read_bytes()).hexdigest()


def main():
    with tempfile.TemporaryDirectory(prefix='skelly-hub-e2e-') as tmp:
        root = Path(tmp)
        env = dict(os.environ, SKELLY_DATA_DIR=str(root / 'server'), SKELLY_HUB_HOME=str(root / 'hub'),
                   SKELLY_HUB_TEST_VST_DIR=str(root / 'vst3'), APPDATA=str(root / 'roaming'))
        env['PYTHONPATH'] = str(PROJECT)
        subprocess.run([sys.executable, '-m', 'server.cli', 'init'], cwd=PROJECT, env=env, check=True, capture_output=True)
        # The test only publishes synthetic .vst3 bytes, never a real or licensed plugin.
        archive=root / 'test.zip'
        sha=make_zip(archive,'SkellyDeEsser')
        free_archive=root / 'free-test.zip'
        make_zip(free_archive,'SkellyEQ')
        subprocess.run([sys.executable, '-m', 'server.cli', 'product-set', 'skelly-deesser', '--tier', 'paid', '--trial-days', '14'],cwd=PROJECT,env=env,check=True,capture_output=True)
        subprocess.run([sys.executable, '-m', 'server.cli', 'release-add','skelly-deesser','0.0.1',str(archive)],cwd=PROJECT,env=env,check=True,capture_output=True)
        subprocess.run([sys.executable, '-m', 'server.cli', 'product-set', 'skelly-eq','--tier','free'],cwd=PROJECT,env=env,check=True,capture_output=True)
        subprocess.run([sys.executable, '-m', 'server.cli', 'release-add','skelly-eq','0.0.1',str(free_archive)],cwd=PROJECT,env=env,check=True,capture_output=True)
        # This release intentionally collides with DeEsser's VST3 bundle name.
        subprocess.run([sys.executable,'-m','server.cli','product-set','skelly-master','--tier','free'],cwd=PROJECT,env=env,check=True,capture_output=True)
        subprocess.run([sys.executable,'-m','server.cli','release-add','skelly-master','0.0.1',str(archive)],cwd=PROJECT,env=env,check=True,capture_output=True)
        server=subprocess.Popen([sys.executable,'-m','uvicorn','server.main:app','--host','127.0.0.1','--port','18765'],cwd=PROJECT,env=env,stdout=subprocess.DEVNULL,stderr=subprocess.PIPE)
        try:
            wait_api('http://127.0.0.1:18765')
            client_exe=root / ('SkellyHubSmoke.exe' if os.name=='nt' else 'skellyhub-smoke')
            subprocess.run(['go','build','-o',str(client_exe),'.'],cwd=PROJECT / 'hub',check=True,stdout=subprocess.DEVNULL)
            hub=subprocess.Popen([str(client_exe),'--headless'],env=env,stdout=subprocess.PIPE,stderr=subprocess.PIPE,text=True,bufsize=1)
            try:
                local=hub.stdout.readline().strip()
                check(local.startswith('http://127.0.0.1:'),f'No local Hub URL: {local!r}')
                with httpx.Client(timeout=30,base_url=local) as c:
                    csrf=c.get('/api/boot').json()['csrf']
                    headers={'X-Skelly-Hub-Token':csrf}
                    post=lambda path,body:c.post(path,json=body,headers=headers)
                    rsp=post('/api/settings',{'api_url':'http://127.0.0.1:18765'})
                    check(rsp.status_code==200,f'settings: {rsp.text}')
                    rsp=post('/api/auth/register',{'email':'smoke@example.com','password':'VeryStrongPassword123!'})
                    check(rsp.status_code==200,f'register: {rsp.text}')
                    rsp=post('/api/auth/login',{'email':'smoke@example.com','password':'VeryStrongPassword123!'})
                    check(rsp.status_code==200,f'login: {rsp.text}')
                    rsp=post('/api/trial',{'slug':'skelly-deesser'})
                    check(rsp.status_code==200,f'trial: {rsp.text}')
                    for slug in ['skelly-deesser','skelly-eq']:
                        rsp=post('/api/install',{'slug':slug})
                        check(rsp.status_code==202,f'install queued: {rsp.text}')
                        job_id=rsp.json()['job_id']
                        end=time.time()+30
                        while time.time()<end:
                            job=c.get('/api/jobs',params={'id':job_id}).json()
                            if job['state'] in ('completed','failed'):break
                            time.sleep(.1)
                        check(job['state']=='completed',f'install failed: {job}')
                    # Third distinct product must NOT overwrite a managed VST3 bundle.
                    rsp=post('/api/install',{'slug':'skelly-master'})
                    check(rsp.status_code==202,f'collision install queue: {rsp.text}')
                    collision_id=rsp.json()['job_id']
                    end=time.time()+20
                    while time.time()<end:
                        collision=c.get('/api/jobs',params={'id':collision_id}).json()
                        if collision['state'] in ('completed','failed'):break
                        time.sleep(.1)
                    check(collision['state']=='failed' and 'collision' in collision.get('error',''),f'Expected safe collision failure: {collision}')
                    plugin=root / 'vst3' / 'SkellyDeEsser.vst3' / 'Contents' / 'x86_64-win' / 'SkellyDeEsser.vst3'
                    check(plugin.is_file(),'VST3 fixture not installed')
                    license_file=root / 'roaming' / 'Skelly' / 'Licenses' / 'skelly-deesser.license'
                    check(license_file.is_file(),'Signed trial license not written')
                    check((root/'roaming'/'Skelly'/'device_id').is_file(),'Device identifier not written')
                    rsp=post('/api/uninstall',{'slug':'skelly-eq'})
                    check(rsp.status_code==200,f'uninstall: {rsp.text}')
                    # Both demo releases use the same bundle name; real projects should use unique VST3 IDs.
                    check(plugin.exists(),'Uninstalling a free plugin removed a different paid plugin')
                    check(not (root/'vst3'/'SkellyEQ.vst3').exists(),'Free VST3 was not removed')
                    state=c.get('/api/state').json()
                    check('skelly-deesser' in state['installed'],'Trial was not recorded')
                    check('skelly-eq' not in state['installed'],'Free plugin uninstall not recorded')
                    post('/api/quit',{})
                print('END-TO-END PASS: account -> trial -> paid download -> SHA install -> free download -> uninstall')
            finally:
                if hub.poll() is None:hub.terminate()
                try:hub.wait(timeout=3)
                except subprocess.TimeoutExpired:hub.kill()
        finally:
            if server.poll() is None:server.terminate()
            try:server.wait(timeout=3)
            except subprocess.TimeoutExpired:server.kill()


if __name__=='__main__':main()
