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
const tag=fs.readFileSync('.github/workflows/release.yml','utf8')
assert.ok(tag.includes("tags: ['v*.*.*']"))
assert.ok(tag.includes('github.ref_protected && !github.event.deleted'))
assert.ok(tag.includes('head_sha="$GITHUB_SHA" -f event=push -f branch=main'))
assert.ok(tag.includes('test "$result" = success'))
assert.ok(!/pull_request|: write|secrets\.|upload-artifact|persist-credentials: true|packages:|id-token:|workflow_dispatch/.test(tag))
assert.equal(tag.match(/needs: gate/g).length,2)
for(const workflow of [verify,tag]){
  const native=workflow.split('  native:\n')[1].split(/\n  \w+:\n/)[0]
  const installed=native.indexOf('npm ci --ignore-scripts --no-audit --no-fund')
  assert.match(native,/^      - run: python3 -B scripts\/candidate\.py --observe$/m)
  const inventory=native.indexOf('- run: python3 -B scripts/tool_inventory.py')
  assert.ok(installed>native.indexOf('go -C tools/checks mod download')&&native.includes('go -C tools/checks mod download'))
  assert.ok(inventory>installed&&inventory<native.indexOf('npm test'),'verify installed tools before browser execution')
  for(const command of ['scripts/smoke.sh','scripts/recovery.py','scripts/client.py','scripts/private_values.py','scripts/study.py','scripts/interchange.py','scripts/intake.py','scripts/review.py --self-test','scripts/ranking.py --self-test','scripts/page_review.cjs','scripts/cost.py','scripts/docs.py','scripts/readme.cjs','scripts/workflow_test.cjs','npm test','make check race']){
    assert.ok(native.includes(command)&&native.indexOf(command)<native.indexOf('scripts/candidate.py'),'missing native check '+command)
  }
  for(const line of workflow.split('\n')){
    if(line.includes('uses:'))assert.match(line,/uses: actions\/[\w-]+@[a-f0-9]{40}( |$)/)
  }
  assert.equal((workflow.match(/actions\/checkout@/g)||[]).length,(workflow.match(/persist-credentials: false/g)||[]).length)
}
assert.ok(!tag.split('  native:\n')[0].includes('checkout@'))
const validation=tag.split('set -euo pipefail\n')[1].split('          repository=')[0]
assert.equal(validation.split('\n').filter(Boolean).length,3)
assert.ok(!validation.includes('$('))
const sha='b'.repeat(40)
for (const [name,kind,head,valid] of [
  ['v0.1.0','tag',sha,true], ['v1.2.30','tag',sha,true],
  ['v1.0.0','branch',sha,false],['v01.0.0','tag',sha,false],
  ['v1.2.3-rc1','tag',sha,false],['v1.2.3;echo X','tag',sha,false],
  ['v1.2.3','tag','abcdef1',false],['v1.2.3','tag',sha.slice(0,39)+'P',false],
  ['v1.2.3','tag','',false],['v1.2.3\nwrong','tag',sha,false],
]) {
  const check=cp.spawnSync('/bin/bash',['-c','set -euo pipefail\n'+validation],{
    env:{GITHUB_REF_TYPE:kind,GITHUB_REF_NAME:name,GITHUB_SHA:head}
  })
  assert.equal(check.status===0,valid,JSON.stringify({name,kind,head}))
}
console.log('Protected release conditions and 10 synthetic ref cases passed')
