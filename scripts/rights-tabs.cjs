// SPDX-License-Identifier: Apache-2.0
const assert=require('node:assert/strict')

module.exports=async function rightsTabs(page,click,origin){
  const context=page.context()
  await click('Open synthetic study')
  const panel=page.locator('#panel'),reader=page.locator('#reader'),list=page.locator('#list')
  const title='Shade trial in plot A, revision'
  await reader.getByText('Verified quotation · r1',{exact:true}).waitFor()
  const received=async()=>await (await page.request.get(origin+'/v1/runs/s1/review-state')).json()
  const before=await received()
  const editor=await context.newPage()
  await editor.goto(page.url())
  await editor.locator('#reader mark').waitFor()
  await editor.getByText('Status and rights',{exact:true}).click()
  await editor.getByRole('button',{name:'Review withdrawal'}).click()
  await page.evaluate(()=>{
    const bus=new BroadcastChannel('lite-scholar-view')
    window.received=[]
    bus.onmessage=e=>window.received.push(e.data)
  })
  await click('Findings')
  await panel.locator('mark').waitFor()
  let reads=0
  const watch=()=>{reads++}
  page.on('request',watch)
  await editor.getByRole('button',{name:'Withdraw this edition permanently'}).click()
  await editor.locator('#message').getByText(/Rights withdrawn/).waitFor()
  await page.getByText(/Source rights changed in another tab/).waitFor()
  await page.waitForFunction(()=>window.received.length>0)
  assert.deepEqual(await page.evaluate(()=>window.received),['rights'])
  page.off('request',watch)
  assert.equal(reads,0)
  assert.equal(await page.locator('mark').count(),0)
  assert.equal(await page.locator('#modal').evaluate(d=>d.open),false)
  assert.equal(await list.getByText(title,{exact:true}).count(),0)
  assert.ok(!(await page.locator('body').textContent()).includes('Shade reduced noon'))
  const after=await received()
  assert.equal(before.revision,after.revision)
  assert.ok(!after.events.some(v=>v.edition==='e2'))
  await click('Reopen snapshot')
  await reader.getByText('Shade and noon canopy temperature in plot B',{exact:true}).waitFor()
  assert.match(await page.locator('#coverage').textContent(),/rights/)
  // Withdraw the next edition via the owner's API alone. There is no
  // browser signal. The event revision still has the same value.
  const {csrf}=await (await page.request.get(origin+'/v1/session')).json()
  const remove=async confirm=>{
    const res=await page.request.post(origin+'/v1/owner/withdraw',{
      headers:{Origin:origin,'X-CSRF':csrf},
      data:{edition:'eb',confirm}
    })
    assert.equal(res.status(),200)
    return res.json()
  }
  assert.equal((await remove((await remove()).digest)).withdrawn,true)
  assert.equal((await received()).revision,before.revision)
  await click('Findings')
  await panel.getByText('Shade always increases crop yield',{exact:true}).waitFor()
  assert.doesNotMatch(await panel.textContent(),/Plot B reported|Shade reduced noon/)
  await page.keyboard.press('Escape')
  assert.doesNotMatch(await reader.textContent(),/plot B/i)
  assert.equal(await list.locator('[data-edition="eb"],[data-edition="e2"]').count(),0)
  assert.match(await page.locator('#coverage').textContent(),/rights · denied · 2 observations/)
  await editor.getByRole('button',{name:'Sign out'}).click()
  await page.locator('#welcome').waitFor()
  assert.equal(await page.locator('#reader').textContent(),'')
  assert.equal(await page.locator('#list').textContent(),'')
  console.log('Two tabs and direct withdrawal · cleared reader, list, open report and two rights gaps at one revision')
}
