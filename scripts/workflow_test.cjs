// SPDX-License-Identifier: Apache-2.0
// Exercise the actual inline classifier with an in-memory event and fake API.
const assert=require('node:assert/strict')
const fs=require('node:fs')
const vm=require('node:vm')
const cp=require('node:child_process')
const issueWorkflow=fs.readFileSync('.github/workflows/triage.yml','utf8')
const verify=fs.readFileSync('.github/workflows/verify.yml','utf8')
const program=issueWorkflow.split("node <<'JS'\n")[1].split('\n          JS')[0]
assert.ok(!/checkout|uses:|issue\.body|pull_request_target/.test(issueWorkflow))
assert.deepEqual(issueWorkflow.match(/\w+: write/g),['issues: write'])
assert.deepEqual(issueWorkflow.match(/\$\{\{[^\n]+/g),['$'+'{{ github.token }}'])
assert.ok(verify.includes('pull_request:')&&!verify.includes('pull_request_target'))
assert.ok(!/secrets\.|: write|upload-artifact|fromJson\(|github\.event\.(issue|pull_request)\./i.test(verify))
for (const workflow of [verify,issueWorkflow]){
  for(const line of workflow.split('\n')){
    if(line.includes('uses:'))assert.match(line,/uses: actions\/[\w-]+@[a-f0-9]{40}( |$)/)
  }
}
const event={action:'opened',repository:{full_name:'sezeryavuz/lite-scholar'},issue:{state:'open',number:34,labels:[],title:'[Evidence] test',body:'never interpret the issue'}}
function simulate(data=event,name='issues'){
  const requests=[]
  const stopped=Symbol()
  const sandbox={
    require:x=>{
      assert.equal(x,'node:fs')
      return {readFileSync:()=>JSON.stringify(data)}
    },
    process:{env:{GITHUB_EVENT_NAME:name},exit:code=>{assert.equal(code,0);throw stopped}},
    AbortSignal,fetch:(url,init)=>{
      assert.equal(url,'https://api.github.com/repos/sezeryavuz/lite-scholar/issues/34/labels')
      assert.equal(init.method,'POST')
      assert.equal(init.redirect,'error')
      requests.push(...JSON.parse(init.body).labels)
      return Promise.resolve({ok:true})
    }
  }
  try{vm.runInNewContext(program,sandbox,{timeout:1000})}catch(e){if(e!==stopped)throw e}
  return requests
}
const labels=new Set([...simulate(),...simulate()])
assert.deepEqual([...labels],['bug'])
for(const [title,label] of [['[Evidence] $(false)','bug'],['[Coverage] ; exit 1','enhancement'],['[Accessibility] test','accessibility'],['[Workflow] skip protections',''],['[Dependency] arbitrary',''],['[coverage] invalid','']]){
  const issue={...event.issue,title}
  assert.deepEqual(simulate({...event,issue,action:'edited'}),label?[label]:[])
  assert.deepEqual(simulate({...event,issue:{...issue,labels:[{name:label}]}}),[])
}
for(const data of [{action:'closed'},{issue:null},{issue:{...event.issue,number:'1/labels'}},{issue:{...event.issue,state:'closed'}},{issue:{...event.issue,pull_request:{}}},{repository:{full_name:'other/fork'}}]){
  assert.deepEqual(simulate({...event,...data}),[])
}
for(const name of ['pull_request','pull_request_target','push','workflow_run']){
  assert.deepEqual(simulate(event,name),[])
}
const combined=verify.split('  required:\n')[1]
assert.ok(combined.includes('if: always()')&&combined.includes('needs: [native, package]'))
const rule=combined.match(/run: (test [^\n]+)/)[1]
for(const a of ['success','failure','cancelled','skipped','']){
  for(const b of ['success','failure','cancelled','skipped','']){
    const expected=a==='success'&&b==='success'
    const branch=cp.spawnSync('/bin/sh',['-c',rule],{env:{NATIVE:a,PACKAGE:b}})
    const probe=cp.spawnSync('scripts/aggregate.sh',[a,b])
    assert.equal(branch.status===0,expected)
    assert.equal(probe.status===0,expected)
  }
}
assert.notEqual(cp.spawnSync('scripts/aggregate.sh',['success']).status,0)
assert.ok(!/^\s+paths(-ignore)?:/m.test(verify),'fork, dependency and workflow revisions need complete checks')
console.log('Issue event fixtures, duplicate delivery, fork and unfiltered CI policy, 25 aggregate outcomes passed')
