// SPDX-License-Identifier: Apache-2.0
const assert=require('node:assert/strict')
const {createHash}=require('node:crypto')
const {execFileSync}=require('node:child_process')
const fs=require('node:fs')
const path=require('node:path')

module.exports=async function attachments(page,click,dir){
  await page.setViewportSize({width:320,height:810})
  const reader=page.locator('#reader'),panel=page.locator('#panel'),coverage=page.locator('#coverage')
  const keyboard=label=>page.getByRole('button',{name:label,exact:true}).press('Enter')
  const within=async node=>assert.ok(await node.evaluate(e=>e.scrollWidth<=e.clientWidth),'horizontal overflow')
  const opens=label=>reader.getByText(label,{exact:true}).press('Enter')
  const input=label=>panel.getByLabel(label,{exact:true})
  const text=Buffer.from('Bulgular\nBağımsız bir gözlem.')
  const plain='Örnek <img src=x> bağımsız sonuç'
  const filename='unused-test-filename'
  let exposed=false,uploads=0,comparisons=0
  page.on('request',r=>{
    if(r.url().includes(filename))exposed=true
    if(r.method()!=='POST')return
    if(r.url().endsWith('/artifacts')){
      uploads++
      if(r.postDataBuffer()?.includes(filename))exposed=true
    }
    if(r.url().endsWith('/attachments'))comparisons++
  })
  await click('Open synthetic study')
  await reader.getByText('Verified quotation · r1',{exact:true}).waitFor()
  const prior=await reader.locator('mark').innerText()
  const start=await page.locator('#runs').inputValue()
  const file=async(format,title,bytes)=>{
    await keyboard('Local files')
    if(format==='text')await panel.getByText('No accessible local files attached.').waitFor()
    await keyboard('Attach a local file')
    await input('Local file').setInputFiles({name:filename+(format==='text'?'.txt':'.pdf'),mimeType:format==='text'?'text/plain':'application/pdf',buffer:bytes})
    await input('Format').selectOption(format)
    await input('File title').fill(title)
    await input('File edition').fill('Candidate 4')
    await input('File language').selectOption(format==='text'?'tr':'en')
    await input('Permission basis').fill('CC0-1.0')
    assert.equal(await panel.locator('input[type=checkbox]:checked').count(),0)
    await within(page.locator('#modal'))
    const before=uploads
    await keyboard('Save separate edition')
    await page.locator('#error').getByText(/confirm local retention/).waitFor()
    assert.equal(uploads,before)
    await input('I may retain and display this file locally.').check()
    await keyboard('Save separate edition')
    await panel.getByText(/Saved edition ·/).waitFor()
    const card=panel.locator('.copy-review').filter({hasText:title})
    assert.ok((await card.textContent()).includes(createHash('sha256').update(bytes).digest('hex')))
    assert.equal(await card.locator('img,iframe').count(),0)
    await within(card)
    await within(page.locator('#modal'))
    assert.equal(await page.locator('#runs').inputValue(),start)
    assert.equal(uploads,before+1)
    assert.equal(comparisons,before)
    await card.getByRole('button',{name:'Open comparison'}).press('Enter')
    await reader.getByRole('heading',{name:title,exact:true}).waitFor()
    await reader.getByText('Passage candidate',{exact:true}).waitFor()
    await reader.getByRole('button',{name:'Local files'}).waitFor()
    assert.equal(await page.evaluate(()=>document.activeElement.id),'reader')
    assert.equal(comparisons,uploads)
    assert.notEqual(await page.locator('#runs').inputValue(),start)
    assert.match(await coverage.innerText(),/Partial coverage/)
    assert.match(await page.locator('#mode').textContent(),/Local file comparison/)
    assert.doesNotMatch(await reader.innerText(),/Verified quotation|unused-test-filename/)
    await within(reader)
    await within(coverage)
    await page.locator('#list').getByText(/Local file · selected separately/).waitFor()
    await keyboard('Changes')
    await panel.getByText('selected local file',{exact:true}).waitFor()
    await page.keyboard.press('Escape')
    await opens('Locate another passage')
    await reader.getByLabel('Section heading').fill(format==='text'?'Bulgular':'Results')
    await reader.getByLabel('Unique literal').fill(format==='text'?'Bağımsız bir gözlem.':'−2')
    await keyboard('Inspect bytes')
  }
  await file('text',plain,text)
  await reader.getByText('[ Bağımsız bir gözlem. ]',{exact:true}).waitFor()
  assert.ok((await reader.innerText()).includes('Bulgular ¶1 · page 1 · bytes [9, '+text.length+')'))
  await keyboard('I compared these words in context')
  await reader.getByText('Verified quotation · owner',{exact:true}).waitFor()
  await keyboard('Return to source record')
  await reader.getByText(prior,{exact:true}).waitFor()
  await keyboard('Local files')
  await keyboard('Inspect saved edition')
  await reader.getByText('[ Bağımsız bir gözlem. ]',{exact:true}).waitFor()
  assert.equal(comparisons,1)
  const previous=async()=>{
    await keyboard('Back to earlier snapshot')
    await reader.getByText(prior,{exact:true}).waitFor()
    assert.equal(await page.locator('#runs').inputValue(),start)
    assert.ok(!(await page.locator('#list').innerText()).includes(plain))
  }
  await previous()
  if(fs.existsSync('bin/lite-pdf')){
    const pdf=path.join(dir,'comparison.pdf')
    execFileSync('python3',['scripts/pdf_fixture.py',pdf])
    await file('pdf','Table to check',fs.readFileSync(pdf))
    await reader.getByText('Printed 3 · original SHA-256').waitFor()
    await reader.locator('canvas[aria-label*="Physical page 4, printed 3"][aria-label*="Selected text: −2"]').waitFor()
    await page.waitForFunction(()=>document.querySelector('#reader canvas')?.width>1000)
    await within(reader)
    await require('./page_view.cjs').denyOther(page)
    await previous()
    console.log('Attached digital PDF · physical page 4, printed 3 and signed value')
  }else{
    assert.ok(!process.env.REQUIRE_PDF,'PDF helper required')
    console.log('Attachment PDF check skipped · no helper')
  }
  assert.equal(exposed,false)
  assert.deepEqual(await page.evaluate(()=>[localStorage.length,sessionStorage.length]),[0,0])
  console.log('Separate Turkish text · consent, hash, unindexed bytes, comparison, new quotation and earlier snapshot at 320 px')
}
