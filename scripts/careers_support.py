"""Shared disposable fixtures. Administrator creation uses the server CLI, not a public route."""
import json,os,subprocess,urllib.request,urllib.error,uuid
base=os.environ.get('TALENTGRID_URL','http://127.0.0.1:3102')
def request(path,method='GET',data=None,token=None,expected=200):
 headers={'Content-Type':'application/json'}
 if token:headers['Authorization']='Bearer '+token
 req=urllib.request.Request(base+path,headers=headers,method=method,data=json.dumps(data).encode() if data is not None else None)
 try:
  with urllib.request.urlopen(req,timeout=15) as r:status=r.status;body=json.load(r)
 except urllib.error.HTTPError as e:status=e.code;body=json.load(e)
 assert status==expected,(method,path,status,body,expected)
 return body
class CareersFixtures:
 def __init__(self):self.marker=uuid.uuid4().hex[:8];self.accounts=[];self.jobs=[];self.password='disposable-careers-check-password'
 def account(self,role):
  email=f'careers-check-{role}-{len(self.accounts)}-{self.marker}@example.test';name=f'Careers QA {role} {self.marker}'
  if role=='admin':
   cmd=['./bin/admin','-email',email,'-name',name] if os.path.exists('./bin/admin') else ['go','run','./cmd/admin','-email',email,'-name',name]
   result=subprocess.run(cmd,input=self.password+'\n',text=True,capture_output=True)
   assert result.returncode==0,'Test administrator setup failed: '+result.stderr
  else:request('/api/users/register','POST',{'email':email,'password':self.password,'full_name':name,'role':role},expected=201)
  token=request('/api/users/login','POST',{'email':email,'password':self.password})['token'];profile=request('/api/me',token=token)
  entry={'email':email,'name':name,'token':token,'id':profile['id'],'role':role};self.accounts.append(entry);return entry
 def job_data(self):
  return {'title':'Careers QA developer '+self.marker,'description':'A temporary test listing for the complete hiring workflow. Removed from public search after validation.','responsibilities':'Build accessible interfaces and test community features.','requirements':'HTML, CSS and JavaScript. Clear communication and thoughtful work.','benefits':'Flexible hours and a collaborative team.','location':'Otukpo','work_style':'remote','employment_type':'full-time','experience_level':'mid','sector_id':request('/api/sectors')[0]['id'],'salary_min':100000,'salary_max':200000,'salary_currency':'NGN','salary_period':'monthly','deadline':''}
 def close(self):
  for token,job in self.jobs:
   try:request('/api/employer/jobs/'+job,'PATCH',{'status':'closed'},token)
   except Exception:pass
  for a in self.accounts:
   try:request('/api/me/deactivate','POST',{},a['token'])
   except Exception:pass
