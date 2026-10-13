#!/usr/bin/env python3
"""Three-role browser journey, using disposable accounts and test job listings."""
import os
from pathlib import Path
from playwright.sync_api import sync_playwright
from careers_support import CareersFixtures,base,request
f=CareersFixtures()
try:
 employer=f.account('client');admin=f.account('admin');seeker=f.account('talent');out=Path(os.environ.get('SCREENSHOT_DIR','tmp/careers-screenshots'));out.mkdir(parents=True,exist_ok=True)
 with sync_playwright() as p:
  settings={'headless':True}
  if os.environ.get('CHROME_PATH'):settings.update(executable_path=os.environ['CHROME_PATH'],args=['--no-sandbox'])
  browser=p.chromium.launch(**settings);pages=[];errors=[]
  def login(a):
   page=browser.new_page(viewport={'width':1440,'height':1000});pages.append(page);page.on('pageerror',lambda e:errors.append(str(e)));page.goto(base+'/#login');page.get_by_label('Email',exact=True).fill(a['email']);page.get_by_label('Password',exact=True).fill(f.password);page.locator('#l-submit').click();return page
  entry=browser.new_page();entry.goto(base);entry.get_by_role('button',name='Post a Job',exact=True).click();entry.get_by_role('button',name='Register as an employer',exact=False).click();entry.wait_for_selector('#r-role');assert entry.locator('#r-role').input_value()=='client';entry.close()
  ep=login(employer);ep.wait_for_selector('#company-profile');assert ep.get_by_label('Organisation / company name',exact=True).count();company=ep.locator('#company-profile');company.locator('[name=company_name]').fill('Careers QA company '+f.marker);company.locator('[name=website]').fill('https://example.com');company.locator('[name=location]').fill('Otukpo');company.locator('[name=description]').fill('Temporary company fixture for browser hiring checks.');company.get_by_role('button',name='Save company profile').click();ep.get_by_text('Company profile saved.',exact=False).wait_for()
  ep.get_by_role('button',name='Create a job',exact=False).click();ep.wait_for_selector('#job-editor');data=f.job_data();editor=ep.locator('#job-editor')
  for name in ['title','description','responsibilities','requirements','benefits','location']:editor.locator('[name='+name+']').fill(data[name])
  for name in ['work_style','employment_type','experience_level','salary_currency','salary_period']:editor.locator('[name='+name+']').select_option(data[name])
  editor.locator('[name=salary_min]').fill('100000');editor.locator('[name=salary_max]').fill('200000');editor.get_by_role('button',name='Save job draft',exact=False).click();ep.wait_for_selector('[data-submit-job]');id=ep.locator('[data-submit-job]').first.get_attribute('data-submit-job');f.jobs.append((employer['token'],id));ep.locator('[data-submit-job]').first.click();ep.get_by_text('Awaiting review',exact=True).wait_for();ep.screenshot(path=str(out/'employer-desktop.png'),full_page=True)
  ap=login(admin);ap.wait_for_selector('[data-review]');form=ap.locator('[data-review="'+id+'"]');form.locator('[name=note]').fill('Automated browser review fixture. This is not a real vacancy.');form.get_by_role('button',name='Approve & publish',exact=True).click();form.wait_for(state='detached');ap.screenshot(path=str(out/'admin-desktop.png'),full_page=True)
  sp=login(seeker);sp.wait_for_selector('#save-profile');sp.get_by_role('button',name='Find Jobs',exact=True).click();sp.get_by_label('Search jobs',exact=True).fill(f.marker);sp.locator('#job-search').get_by_role('button',name='Find jobs',exact=False).click();sp.wait_for_selector('[data-job="'+id+'"]');assert sp.locator('.job-organisation').filter(has_text='Careers QA company '+f.marker).count();sp.screenshot(path=str(out/'jobs-desktop.png'),full_page=True);sp.locator('[data-job="'+id+'"]').first.click();sp.wait_for_selector('#apply-job');sp.locator('[name=cover_letter]').fill('I enjoy building accessible interfaces and would like to contribute to your team.');sp.locator('[name=portfolio_url]').fill('https://example.com/portfolio');sp.locator('[name=consent]').check();sp.get_by_role('button',name='Send application',exact=False).click();sp.get_by_text('You applied for this job.',exact=False).wait_for();sp.get_by_role('button',name='View my applications',exact=True).click();sp.get_by_text('applied',exact=True).wait_for()
  ep.get_by_role('button',name='Applicants',exact=True).click();ep.get_by_role('button',name='Mark shortlisted',exact=True).click();ep.get_by_text('shortlisted',exact=True).wait_for();sp.reload();sp.get_by_text('shortlisted',exact=True).wait_for();sp.screenshot(path=str(out/'applications-desktop.png'),full_page=True)
  sp.once('dialog',lambda d:d.accept());sp.get_by_role('button',name='Withdraw application',exact=True).click();sp.get_by_text('withdrawn',exact=True).wait_for();ep.reload();ep.get_by_text('This applicant withdrew.',exact=False).wait_for();assert not ep.get_by_text(seeker['email'],exact=True).count()
  for page in pages:
   for width in [320,390,768]:
    page.set_viewport_size({'width':width,'height':844});assert page.evaluate('document.documentElement.scrollWidth<=innerWidth'),(page.url,width)
  sp.get_by_role('button',name='Find Jobs',exact=True).click();sp.wait_for_selector('#job-search');sp.screenshot(path=str(out/'jobs-mobile.png'),full_page=True)
  assert not errors,errors;browser.close();print('PASS: employer login/company/job draft/submission, administrator approval, public discovery, job-seeker consent/application, employer shortlisting, applicant tracking/withdrawal, three-role mobile layouts and zero JavaScript errors')
finally:f.close()
