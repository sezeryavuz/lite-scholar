// SPDX-License-Identifier: Apache-2.0
const assert=require('node:assert/strict')

module.exports=async function findingLinks(page,click){
  const panel=page.locator('#panel'),reader=page.locator('#reader')
  await page.setViewportSize({width:320,height:840})
  await click('Open synthetic study')
  await reader.getByText('Verified quotation · r1',{exact:true}).waitFor()
  await reader.getByText('Locate another passage',{exact:true}).click()
  await reader.getByLabel('Section heading').fill('Results')
  await reader.getByLabel('Unique literal').fill('2 C')
  await click('Inspect bytes')
  await reader.getByText('[ 2 C ]',{exact:true}).waitFor()
  await click('I compared these words in context')
  await reader.getByText('Verified quotation · owner',{exact:true}).waitFor()
  await click('Add interpretation')
  await panel.getByLabel('Verified evidence').selectOption({index:2})
  await panel.getByLabel('Your interpretation').fill('Magnitude in plot A')
  await panel.getByLabel('Stance').selectOption('supports')
  await panel.getByLabel('Rationale and limitations').fill('Read the reported unit in its original setting.')
  await click('Save interpretation')
  await reader.getByText(/Magnitude in plot A/).waitFor()
  const exact=async()=>{
    await reader.getByText('Verified quotation · owner',{exact:true}).waitFor()
    assert.equal(await reader.locator('mark').textContent(),'[ 2 C ]')
    await reader.getByText('Results ¶1 · page 1 · bytes [49, 52)',{exact:true}).waitFor()
  }
  const entry=panel.locator('.finding').filter({hasText:'Magnitude in plot A'})
  const jump=async()=>{
    await click('Findings')
    await entry.getByText('2 C',{exact:true}).waitFor()
    await entry.getByText(/Verified quotation · Results ¶1 · page 1 · bytes \[49, 52\)/).waitFor()
    await entry.getByRole('button',{name:'Shade trial in plot A, revision'}).press('Enter')
  }
  await exact()
  await jump()
  await exact()
  await click('Findings')
  const prior=panel.locator('.finding').filter({hasText:'In plot A the revised report'})
  await prior.getByRole('button',{name:'Shade trial in plot A, revision'}).press('Enter')
  await reader.getByText('Verified quotation · r1',{exact:true}).waitFor()
  assert.equal(await reader.locator('mark').textContent(),'[ Shade reduced noon canopy temperature by 2 C in plot A. ]')

  const blocked=async text=>{
    await reader.getByRole('alert').filter({hasText:text}).waitFor()
    assert.equal(await reader.locator('mark').count(),0)
    assert.equal(await reader.getByRole('button',{name:'Add interpretation'}).count(),0)
    await click('Reopen snapshot')
    await reader.getByText('Verified quotation · r1',{exact:true}).waitFor()
  }
  const editor=await page.context().newPage()
  await editor.goto(page.url())
  await editor.locator('#reader mark').waitFor()
  await editor.getByRole('button',{name:'Record decision'}).click()
  await editor.getByLabel('Details',{exact:true}).fill('Later independent assessment')
  // Deliver a valid response only after a different tab advanced the review.
  let release
  const resume=new Promise(resolve=>{release=resolve})
  let ready,deadline
  const paused=new Promise((resolve,reject)=>{
    ready=resolve
    deadline=setTimeout(()=>reject(Error('No intercepted citation response')),8000)
  })
  await page.route('**/v1/editions/e2/passages?*',async route=>{
    const response=await route.fetch()
    ready()
    await resume
    await route.fulfill({response})
  },{times:1})
  try{
    await Promise.all([jump(),paused])
    await editor.getByRole('button',{name:'Save decision'}).click()
    await editor.locator('#reader').getByText(/Later independent assessment/).waitFor()
  }finally{clearTimeout(deadline);release();await editor.close()}
  await blocked('The review changed')
  await page.route('**/v1/runs/s1/review-state',route=>route.fulfill({status:503,json:{error:{code:'unavailable'}}}),{times:1})
  await jump()
  await blocked('The current review is unavailable')
  for(const change of [{edition:'e1'},{quote:'2 F'},{quote_sha256:'0'.repeat(64)},{locator:{section:'Results',paragraph:1,page:2,utf8_bytes:[49,52]}}]){
    await page.route('**/v1/editions/e2/passages?*',async route=>{
      const response=await route.fetch()
      await route.fulfill({response,json:{...await response.json(),...change}})
    },{times:1})
    await jump()
    await blocked('Citation no longer matches')
  }
  await jump()
  await exact()
  console.log('Finding links · same edition, different byte ranges, concurrent change and unavailable review passed')
}
