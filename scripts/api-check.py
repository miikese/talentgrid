#!/usr/bin/env python3
"""Run against a disposable database. Creates clearly named test accounts and deactivates them."""
import json, os, time, urllib.request, urllib.error, urllib.parse, uuid
base=os.environ.get('TALENTGRID_URL','http://127.0.0.1:3102')
def request(path,method='GET',data=None,token=None,expected=200):
 headers={'Content-Type':'application/json'}
 if token:headers['Authorization']='Bearer '+token
 req=urllib.request.Request(base+path, data=json.dumps(data).encode() if data is not None else None,headers=headers,method=method)
 try:
  with urllib.request.urlopen(req,timeout=10) as res:status=res.status;body=json.load(res)
 except urllib.error.HTTPError as e:status=e.code;body=json.load(e)
 assert status==expected,(method,path,status,body,expected)
 return body
for _ in range(60):
 try:request('/health');break
 except (OSError,AssertionError):time.sleep(1)
else:raise RuntimeError('API did not start')
password='local-test-password';suffix=uuid.uuid4().hex[:10];accounts=[]
def register(role):
 email=f'api-check-{role}-{len(accounts)}-{suffix}@example.test'
 data={'email':email,'password':password,'full_name':'API check '+role+' '+suffix,'role':role}
 profile=request('/api/users/register','POST',data,expected=201);accounts.append((email,profile['id']))
 request('/api/users/register','POST',data,expected=409)
 token=request('/api/users/login','POST',{'email':email,'password':password})['token'];return profile,token,email
try:
 talent,talent_token,talent_email=register('talent');client,client_token,_=register('client');other,other_token,_=register('talent')
 request('/api/users/register','POST',{'email':'invalid@example.test','password':password,'full_name':'Test','role':'admin'},expected=400)
 request('/api/me',expected=401)
 request('/api/me','PATCH',{'bio':'A deliberate database integration test profile','location':'Otukpo','phone':'+2348012345678','remote_pref':'remote','availability':'open'},talent_token)
 sectors=request('/api/sectors');skills=request('/api/skills');assert sectors and skills
 request('/api/me/sector','PUT',{'sector_id':sectors[0]['id']},talent_token)
 request('/api/me/skills','PUT',{'skill_ids':[skills[0]['id']]},talent_token)
 profile=request('/api/users/'+talent['id']);assert 'email' not in profile and 'phone' not in profile
 assert request('/api/me',token=talent_token)['phone']=='+2348012345678'
 qs=urllib.parse.urlencode({'q':suffix,'remote':'remote','skill':skills[0]['name'],'sort':'name'})
 results=request('/api/talent?'+qs);assert any(p['id']==talent['id'] for p in results['data']),results
 request('/api/talent?sort=invalid',expected=400);request('/api/talent?page=0',expected=400)
 contact=request('/api/talent/'+talent['id']+'/contact-request','POST',{'message':'A clear project brief for the test.'},client_token,201)
 assert 'talent_email' not in request('/api/me/contact-requests',token=client_token)[0]
 request('/api/talent/'+talent['id']+'/contact-request','POST',{'message':'Duplicate'},client_token,409)
 request('/api/me/contact-requests/'+contact['id'],'PATCH',{'status':'approved'},other_token,404)
 request('/api/me/contact-requests/'+contact['id'],'PATCH',{'status':'approved'},talent_token)
 requests=request('/api/me/contact-requests',token=client_token);assert requests[0]['status']=='approved' and requests[0]['talent_email']==talent_email and requests[0]['talent_phone']=='+2348012345678'
 assert 'talent_email' not in request('/api/me/contact-requests',token=talent_token)[0]
 request('/api/me/password','PATCH',{'current_password':password,'new_password':password+'-new'},talent_token)
 request('/api/me',token=talent_token,expected=401)
 talent_token=request('/api/users/login','POST',{'email':talent_email,'password':password+'-new'})['token']
 request('/api/me/deactivate','POST',{},talent_token);request('/api/me',token=talent_token,expected=401)
 request('/api/users/'+talent['id'],expected=404)
 token=request('/api/users/reactivate','POST',{'email':talent_email,'password':password+'-new'})['token']
 request('/api/me',token=token);request('/api/me/deactivate','POST',{},token)
 print('PASS: registration, duplicate/role validation, profile updates and privacy, skills/sector search, sorting, contact ownership, password revocation, deactivation and reactivation')
finally:
 for email,id in accounts:
  try:
   token=request('/api/users/login','POST',{'email':email,'password':password+'-new' if email==locals().get('talent_email') and locals().get('token') else password})['token']
   request('/api/me/deactivate','POST',{},token)
  except Exception:pass
