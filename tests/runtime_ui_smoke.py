"""Actual Go Hub + embedded browser frontend, no mocked API or remote account."""
import os
import queue
import re
import subprocess
import tempfile
import threading
from pathlib import Path

from playwright.sync_api import sync_playwright

ROOT = Path(__file__).resolve().parents[1]


def main():
    source = (ROOT / 'hub' / 'main.go').read_text(encoding='utf-8')
    match = re.search(r'\b(?:const|var)\s+HubVersion\s*=\s*"([^"]+)"', source)
    assert match, 'Cannot determine source version'
    expected = match.group(1)
    with tempfile.TemporaryDirectory(prefix='skelly-runtime-qa-') as tmp:
        work = Path(tmp)
        exe = work / ('hub.exe' if os.name == 'nt' else 'hub')
        subprocess.run(['go', 'build', '-o', str(exe), '.'], cwd=ROOT / 'hub', check=True, timeout=180)
        env = dict(os.environ, SKELLY_HUB_HOME=str(work/'hub-data'), APPDATA=str(work/'appdata'),
                   SKELLY_HUB_TEST_VST_DIR=str(work/'vst3'))
        proc = subprocess.Popen([str(exe), '--headless'], env=env, stdout=subprocess.PIPE,
                                stderr=subprocess.DEVNULL, text=True)
        try:
            url_queue = queue.Queue(maxsize=1)
            threading.Thread(target=lambda: url_queue.put(proc.stdout.readline().strip()), daemon=True).start()
            url = url_queue.get(timeout=20)
            assert url.startswith('http://127.0.0.1:'), url
            with sync_playwright() as playwright:
                browser = playwright.chromium.launch(headless=True)
                try:
                    page = browser.new_page(viewport={'width':1440,'height':900})
                    errors = []
                    page.on('pageerror', lambda error: errors.append(str(error)))
                    page.goto(url, timeout=20000)
                    page.locator('#welcome-screen:visible').wait_for(timeout=15000)
                    assert page.locator('.welcome-build').inner_text() == 'HUB / ' + expected
                    page.screenshot(path=str(ROOT/'screenshot_runtime_welcome.png'))
                    page.locator('[data-welcome=continue]').click()
                    page.locator('.hero h1').wait_for(timeout=15000)
                    assert 'EVERYTHING SKELLY' in page.locator('.hero h1').inner_text()
                    page.screenshot(path=str(ROOT/'screenshot_runtime_home.png'))
                    page.locator('[data-nav=settings]').click()
                    assert 'Legacy QA' in page.locator('.system-details').inner_text()
                    assert expected in page.locator('.system-details').inner_text()
                    page.screenshot(path=str(ROOT/'screenshot_runtime_settings.png'))
                    page.locator('[data-action=recovery-report]').click()
                    assert page.locator('.dialog h2').inner_text() == 'Skell Recovery'
                    assert 'not provisioned' in page.locator('.dialog .modal-desc').inner_text()
                    page.screenshot(path=str(ROOT/'screenshot_runtime_recovery.png'))
                    page.locator('.dialog [data-action=close]').click()
                    page.set_viewport_size({'width':390,'height':844})
                    assert page.evaluate('document.documentElement.scrollWidth <= innerWidth')
                    assert not errors, errors
                    page.screenshot(path=str(ROOT/'screenshot_runtime_mobile.png'))
                finally:
                    browser.close()
        finally:
            proc.terminate()
            try:
                proc.wait(timeout=10)
            except subprocess.TimeoutExpired:
                proc.kill()
                proc.wait(timeout=10)
            if proc.stdout:
                proc.stdout.close()
    print('ACTUAL GO HUB BROWSER PASS: welcome, offline, settings, runtime policy, mobile')


if __name__ == '__main__':
    main()
