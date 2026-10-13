#!/usr/bin/env python3
"""Real browser journeys against a local test database. Requires Python Playwright."""
import json, os, uuid, urllib.request, urllib.error
from pathlib import Path
from playwright.sync_api import sync_playwright
base=os.environ.get('TALENTGRID_URL','http://127.0.0.1:3102');marker=uuid.uuid4().hex[:8];users=[]
password='browser-check-password'
def api(path,method='GET',data=None,token=None):
 headers={'Content-Type':'application/json'}
 if token:headers['Authorization']='Bearer '+token
 with urllib.request.urlopen(urllib.request.Request(base+path,headers=headers,method=method,data=json.dumps(data).encode() if data is not None else None)) as r:return json.load(r)
try:
 sectors=api('/api/sectors');skills=api('/api/skills')
 for i,name in enumerate(['Amina','Emmanuel','Chika']):
  email=f'browser-check-{marker}-{i}@example.test'
  user=api('/api/users/register','POST',{'email':email,'password':password,'full_name':f'Browser check {name} {marker}','role':'talent'})
  token=api('/api/users/login','POST',{'email':email,'password':password})['token'];users.append(token)
  api('/api/me','PATCH',{'bio':'A browser test profile for professional discovery. This fixture is deactivated after the check.','location':'Otukpo','remote_pref':'remote','rate_min':10000,'rate_max':30000,'rate_type':'project'},token)
  api('/api/me/sector','PUT',{'sector_id':sectors[0]['id']},token)
  api('/api/me/skills','PUT',{'skill_ids':[skills[0]['id']]},token)
 out=Path(os.environ.get('SCREENSHOT_DIR','tmp/screenshots'));out.mkdir(parents=True,exist_ok=True)
 with sync_playwright() as p:
  options={'headless':True}
  if os.environ.get('CHROME_PATH'):options['executable_path']=os.environ['CHROME_PATH'];options['args']=['--no-sandbox']
  browser=p.chromium.launch(**options);page=browser.new_page(viewport={'width':1440,'height':1000});errors=[];page.on('pageerror',lambda e:errors.append(str(e)))
  page.goto(base);page.get_by_label('Search talent',exact=True).fill(marker);page.get_by_role('button',name='Search talent',exact=False).click();page.wait_for_selector('.talent-card');assert page.locator('.talent-card').count()==3
  page.screenshot(path=str(out/'desktop.png'),full_page=True)
  for button in page.locator('[data-save]').all():button.click()
  page.once('dialog',lambda d:d.accept('Otukpo collaborators'));page.get_by_role('button',name='Save search',exact=True).click();page.wait_for_selector('[data-search]')
  page.get_by_role('button',name='My shortlist',exact=True).click();page.wait_for_selector('table');assert page.locator('thead th').count()==4
  page.screenshot(path=str(out/'comparison.png'),full_page=True)
  page.reload();page.wait_for_selector('table');assert page.locator('.talent-card').count()==3
  page.locator('[data-profile]').first.click();page.wait_for_selector('#share-profile');assert '/#talent/' in page.url;page.reload();page.wait_for_selector('#share-profile')
  page.get_by_role('button',name='Browse Talent',exact=True).click();page.wait_for_selector('[data-search]');page.set_viewport_size({'width':390,'height':844});page.screenshot(path=str(out/'mobile.png'),full_page=True);assert page.evaluate('document.documentElement.scrollWidth<=innerWidth')
  page.get_by_role('button',name='Log in',exact=True).click();page.get_by_label('Email',exact=True).fill(f'browser-check-{marker}-0@example.test');page.get_by_label('Password',exact=True).fill(password);page.get_by_label('Password',exact=True).press('Enter');page.wait_for_selector('#save-profile')
  assert not errors,errors;print('PASS: real discovery, shortlist persistence, three-person comparison, saved search, profile deep link, login, desktop and mobile; zero browser errors')
  browser.close()
finally:
 for token in users:
  try:api('/api/me/deactivate','POST',{},token)
  except Exception:pass
