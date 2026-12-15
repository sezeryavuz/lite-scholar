// SPDX-License-Identifier: Apache-2.0
const assert=require('node:assert/strict')
const fs=require('node:fs'),os=require('node:os'),path=require('node:path')
const {spawn,execFileSync}=require('node:child_process')
const {chromium}=require('playwright')
const {once}=require('node:events')
const dir=fs.mkdtempSync(path.join(os.tmpdir(),'lite-scholar-test-'))
const bin=process.env.LITE_BIN||'bin/lite-scholar'
const briefs=process.argv.includes('--briefs'),announcements=process.argv.includes('--announcements')
const app=spawn(bin,['serve','--practice-ui','--lab',...(announcements?['--announcements']:[]),...(briefs?['--briefs']:[]),'--port','0','--data',dir],{stdio:['ignore','pipe','inherit']})
const shots=process.env.CAPTURE
async function main(){
  let line=''
  for await (const chunk of app.stdout){line+=chunk;if(line.includes('code:'))break}
  const [,origin,code]=line.match(/Open (http:\/\/127.0.0.1:\d+)\nOne-time local code: (\S+)/)
  const browser=await chromium.launch({channel:process.env.CHROME_CHANNEL||'chrome',args:['--disable-background-networking','--disable-sync','--disable-component-update']})
  try{
    const context=await browser.newContext({viewport:{width:1390,height:1050},reducedMotion:'reduce'})
    context.setDefaultTimeout(5000)
    const page=await context.newPage()
    let external=0
    const errors=[]
    let limited=0
    page.on('response',response=>{if(response.status()===429)limited++})
    context.on('weberror',e=>errors.push(e.error().message))
    await context.route('**/*',route=>{
      if(new URL(route.request().url()).origin!==origin){external++;return route.abort()}
      return route.continue()
    })
    const click=name=>page.getByRole('button',{name,exact:true}).click()
    const shot=async name=>{if(shots)await page.screenshot({path:path.join(shots,name+'.png')})}
    await page.goto(origin)
    await page.fill('#code',code)
    // Hold the write until a separate client has verified the unauthenticated boundary.
    const testingLogin=process.argv.includes('--options')
    let release
    if(testingLogin){
      const gate=new Promise(resolve=>{release=resolve})
      await page.route(origin+'/v1/session',async route=>{
        if(route.request().method()==='POST')await gate
        await route.fallback()
      })
    }
    await page.press('#code','Enter')
    if(testingLogin){
      try{assert.equal((await page.request.get(origin+'/v1/owner/providers')).status(),401)}
      finally{release()}
    }
    await page.locator('#workspace').waitFor()
    if(process.argv.includes('--consumer')){
      await click('Search sources')
      await page.getByText(/First save a question/).waitFor()
      await click('Close')
      await page.fill('#query','shade canopy temperature')
      await click('Search locally')
      await page.locator('#tools').waitFor()
      await click('Türkçe')
      await click('Kaynaklarda ara')
      await click('Çevrimdışı örneği önizle')
      await page.getByText(/Dış istek yok/).waitFor()
      await click('Çevrimdışı örneği çalıştır')
      await page.locator('#coverage').getByText(/Kısmi kapsama/).waitFor()
      assert.match(await page.locator('#mode').textContent(),/Çevrimdışı örnek/)
      await click('Ayarlar')
      await click('Uygulama erişimi')
      await page.setViewportSize({width:360,height:800})
      await click('Erişim ver')
      const token=page.getByLabel('Tek seferlik gösterim')
      assert.equal(await token.getAttribute('type'),'password')
      assert.equal(await page.locator('dialog').evaluate(x=>x.scrollWidth<=x.clientWidth+1),true)
      await click('Bu istemciyi iptal et')
      await page.getByText('Yetki kaldırıldı').waitFor()
      assert.deepEqual(await page.evaluate(()=>[localStorage.length,sessionStorage.length]),[0,0])
      assert.equal(limited+external,0)
      assert.deepEqual(errors,[])
      console.log('Bilingual practice, partial coverage and revocation verified offline')
      return
    }
    if(process.argv.includes('--bibliography')){
      await require('./bibliography.cjs')(page,click,origin,shot)
      assert.equal(limited,0)
      assert.equal(external,0)
      assert.deepEqual(errors,[])
      return
    }
    if(process.argv.includes('--rights-tabs')){
      await require('./rights-tabs.cjs')(page,click,origin)
      assert.equal(limited,0)
      assert.equal(external,0)
      assert.deepEqual(errors,[])
      return
    }
    if(process.argv.includes('--finding-links')){
      await require('./finding-links.cjs')(page,click)
      await require('./finding-notes.cjs')(page,click)
      assert.equal(limited,0)
      assert.equal(external,0)
      assert.deepEqual(errors,[])
      return
    }
    if(announcements){
      await require('./announcements.cjs')(page,click)
      assert.equal(limited,0)
      assert.equal(external,0)
      assert.deepEqual(errors,[])
      return
    }
    if(process.argv.includes('--attachments')){
      await click('Import')
      await page.getByRole('button',{name:'Import to library'}).waitFor()
      assert.equal(await page.locator('#panel').getByText('Add an announcement',{exact:true}).count(),0)
      await page.keyboard.press('Escape')
      await require('./attachments.cjs')(page,click,dir)
      assert.equal(limited,0)
      assert.equal(external,0)
      assert.deepEqual(errors,[])
      return
    }
    if(process.argv.includes('--windows')){
      await require('./windows.cjs')(page,click,shot)
      assert.equal(external,0)
      assert.deepEqual(errors,[])
      return
    }
    if(process.argv.includes('--options')){
      await require('./options.cjs')(page,click,shot)
      assert.equal(external,0)
      assert.deepEqual(errors,[])
      return
    }
    if(process.argv.includes('--cache')){
      await require('./cache.cjs')(page,click)
      assert.equal(external,0)
      assert.deepEqual(errors,[])
      return
    }
    if(process.argv.includes('--locations')){
      await require('./locations.cjs')(page,click)
      assert.equal(external,0)
      assert.deepEqual(errors,[])
      return
    }
    if(process.argv.includes('--index-date')){
      await require('./index-date.cjs')(page,click)
      assert.equal(external,0)
      assert.deepEqual(errors,[])
      return
    }
    if(process.argv.includes('--national')){
      await require('./national.cjs')(page,click)
      assert.equal(external,0)
      assert.deepEqual(errors,[])
      return
    }
    if(process.argv.includes('--biomed')){
      await require('./biomed.cjs')(page,click)
      assert.equal(external,0)
      assert.deepEqual(errors,[])
      return
    }
    if(process.argv.includes('--datasets')){
      await require('./datasets.cjs')(page,click)
      assert.equal(external,0)
      assert.deepEqual(errors,[])
      return
    }
    if(process.argv.includes('--deposits')){
      await require('./deposits.cjs')(page,click)
      assert.equal(external,0)
      assert.deepEqual(errors,[])
      return
    }
    // Keep independent studies in separate temporary libraries. This also
    // keeps each case within the unchanged per-session request policy.
    if(process.argv.includes('--repository')||process.argv.includes('--loading')){
      if(process.argv.includes('--repository'))await require('./repository.cjs')(page,click)
      await require('./loading.cjs')(page,click)
      assert.equal(limited,0)
      assert.equal(external,0)
      assert.deepEqual(errors,[])
      return
    }
    if(process.argv.includes('--pmc')||process.argv.includes('--pmc-fallback')){
      await require('./pmc.cjs')(page,click,process.argv.includes('--pmc-fallback'))
      assert.equal(limited,0)
      assert.equal(external,0)
      assert.deepEqual(errors,[])
      return
    }
    if(process.argv.includes('--academic')){
      await require('./academic.cjs')(page,click)
      assert.equal(limited,0)
      assert.equal(external,0)
      assert.deepEqual(errors,[])
      return
    }
    if(process.argv.includes('--hn')){
      await require('./hn.cjs')(page,click)
      assert.equal(limited,0)
      assert.equal(external,0)
      assert.deepEqual(errors,[])
      return
    }
    if(process.argv.includes('--community')||process.argv.includes('--feeds')){
      if(process.argv.includes('--community')){
        await require('./stack.cjs')(page,click)
        await click('New question')
      }
      await require('./feeds.cjs')(page,click)
      if(process.argv.includes('--community')){
        await click('New question')
        await require('./forum.cjs')(page,click)
      }
      assert.equal(limited,0)
      assert.equal(external,0)
      assert.deepEqual(errors,[])
      return
    }
    if(process.argv.includes('--project')){
      await require('./project.cjs')(page,click)
      assert.equal(limited,0)
      assert.equal(external,0)
      assert.deepEqual(errors,[])
      return
    }
    if(process.argv.includes('--products')){
      await require('./products.cjs')(page,click)
      assert.equal(limited,0)
      assert.equal(external,0)
      assert.deepEqual(errors,[])
      return
    }
    if(process.argv.includes('--data')){
      await require('./deposits.cjs')(page,click)
      await click('New question')
      await require('./datasets.cjs')(page,click)
      await click('New question')
      await require('./products.cjs')(page,click)
      await click('New question')
      await require('./project.cjs')(page,click)
      assert.equal(limited,0)
      assert.equal(external,0)
      assert.deepEqual(errors,[])
      return
    }
    if(process.argv.includes('--catalog')){
      await require('./notices.cjs')(page,click)
      await require('./strategy.cjs')(page,click,shot)
      await require('./arrivals.cjs')(page,click)
      await click('New question')
      await require('./biomed.cjs')(page,click)
      assert.equal(external,0)
      assert.deepEqual(errors,[])
      await click('New question')
      await require('./national.cjs')(page,click)
      await click('New question')
      await require('./index-date.cjs')(page,click)
      await click('New question')
      await require('./locations.cjs')(page,click)
      assert.equal(limited,0)
      assert.equal(external,0)
      assert.deepEqual(errors,[])
      console.log('Offline catalog and question editor passed')
      return
    }
    await click('Open synthetic study')
    await page.waitForSelector('#reader mark')
    assert.equal(await page.textContent('mark'),'[ Shade reduced noon canopy temperature by 2 C in plot A. ]')
    assert.match(await page.innerText('#coverage'),/Partial/)
    if(process.argv.includes('--regions')){
      await require('./linked-cells.cjs')(page,click,dir,shot)
      assert.equal(external,0)
      assert.deepEqual(errors,[])
      return
    }
    if(process.argv.includes('--compare')){
      await require('./compare.cjs')(page,click,shot)
      await require('./reading.cjs')(page,click,shot)
      if(fs.existsSync('bin/lite-pdf'))await require('./linked-cells.cjs')(page,click,dir,shot)
      assert.equal(external,0)
      assert.deepEqual(errors,[])
      return
    }
    if(briefs){
      await require('./brief.cjs')(page,click,shot)
      assert.equal(external,0)
      assert.deepEqual(errors,[])
      return
    }
    await shot('library')
    await require('./citation-checks.cjs')(page,click,dir,origin,shot)
    if(process.argv.includes('--review-state')){
      assert.equal(external,0)
      assert.deepEqual(errors,[])
      return
    }
    await require('./navigation.cjs')(page,origin,click)
    await page.locator('#list button').first().focus()
    await page.keyboard.press('ArrowDown')
    await page.keyboard.press('Enter')
    await page.locator('#reader h2').filter({hasText:'plot B'}).waitFor()
    await page.keyboard.press('Home')
    await page.keyboard.press('Enter')
    await page.waitForSelector('#reader mark')
    await require('./findings.cjs')(page,click,shot)
    await click('Changes')
    await page.getByText('coverage gap',{exact:true}).waitFor()
    await page.getByText('ok → throttled 429 · retry after 120 s').waitFor()
    await page.getByText('Previously missed · older report').waitFor()
    await page.getByText('new publication',{exact:true}).waitFor()
    await shot('changes')
    await page.keyboard.press('Escape')
    await click('Export')
    await click('Local bundle')
    const download=page.waitForEvent('download')
    await click('Confirm and download')
    const file=fs.readFileSync(await (await download).path())
    const cli=execFileSync(bin,['example','--data',path.join(dir,'separate')])
    assert.ok(file.equals(cli),'UI and separate offline installation differ')
    await page.keyboard.press('Escape')
    await click('Export')
    await click('Stream local bundle')
    const stream=page.waitForEvent('download')
    await click('Verify and download')
    assert.ok(fs.readFileSync(await (await stream).path()).equals(cli),'read-only export differs')
    await page.keyboard.press('Escape')
    await require('./lab.cjs')(browser,page,origin)
    await page.selectOption('#runs','s0')
    await page.locator('#reader mark').filter({hasText:'3 C in plot A'}).waitFor()
    await page.locator('#reader').getByText(/Current · superseded/).waitFor()
    assert.equal(await page.locator('#reader').getByText(/Verified quotation/).count(),0)
    const alternate=page.locator('#list button[aria-pressed=false]').first()
    await alternate.hover()
    const selected=page.locator('#list button[aria-pressed=true]')
    assert.equal(await selected.count(),1)
    const selectionStyle=button=>getComputedStyle(button).boxShadow
    assert.notEqual(await selected.evaluate(selectionStyle),await alternate.evaluate(selectionStyle))
    await page.mouse.move(0,0)
    await page.focus('#runs')
    await page.evaluate(()=>scrollTo(0,0))
    await shot('superseded')
    await page.selectOption('#runs','s1')
    await page.waitForSelector('#reader mark')
    await click('Settings')
    await page.getByText('Settings → Providers').waitFor()
    await page.getByText('Operator status',{exact:true}).click()
    await page.getByText(/Oldest open gap in view/).waitFor()
    await page.getByText(/^openalex · .*1 throttle/).waitFor()
    await page.getByText('Storage · normal',{exact:true}).click()
    await click('Preview cleanup')
    await page.getByText(/saved research and decisions/).waitFor()
    assert.equal(await page.getByRole('button',{name:'Confirm cleanup'}).count(),0)
    await click('Close')
    await click('Settings')
    await page.getByText('hn_official · anonymous · off',{exact:true}).click()
    await page.getByText('recent · synthetic only',{exact:true}).click()
    await page.getByText(/12 starts in a fresh minute/).filter({visible:true}).waitFor()
    await page.getByText('notice_csv · local · manual',{exact:true}).click()
    await page.getByLabel('Block local notice CSV import').waitFor()
    await page.getByText('crossref · anonymous · off',{exact:true}).click()
    await page.getByLabel(/^crossref requested starts/).fill('3')
    await click('Review crossref limit')
    await page.getByText(/Requested 3.*effective 1.*1000 ms/).waitFor()
    await click('Apply source limit')
    await page.getByText('Settings → Providers').waitFor()
    await require('./credentials.cjs')(page,click)
    await page.keyboard.press('Escape')
    assert.deepEqual(await page.evaluate(()=>[localStorage.length,sessionStorage.length,document.cookie]),[0,0,''])
    if(fs.existsSync('bin/lite-pdf')){
      const pdf=path.join(dir,'table.pdf')
      execFileSync('python3',['scripts/pdf_fixture.py',pdf])
      await click('Import')
      await page.locator('input[type=file]').setInputFiles(pdf)
      await page.locator('#panel select').first().selectOption('pdf')
      await page.getByLabel('Title',{exact:true}).fill('Canopy temperature · field table')
      await page.getByLabel('Edition',{exact:true}).fill('2')
      await page.getByLabel('Permission basis').fill('CC0-1.0')
      await page.getByLabel('I may retain, display and index this file locally.',{exact:true}).check()
      await click('Import to library')
      await page.getByText(/1 imported/).waitFor()
      await click('Refresh locally')
      await page.getByText('Since the previous snapshot').waitFor()
      await page.getByLabel('Compare with',{exact:true}).selectOption('s0')
      await page.getByText('Compared with the selected snapshot',{exact:true}).waitFor()
      await page.getByLabel('Compare with',{exact:true}).selectOption('s1')
      await page.getByText('Since the previous snapshot').waitFor()
      await page.keyboard.press('Escape')
      await page.getByText('Canopy temperature · field table',{exact:true}).first().click()
      await page.getByText('Locate another passage').click()
      await page.getByLabel('Section heading').fill('Results')
      await page.getByLabel('Unique literal').fill('−2')
      const located=page.waitForResponse(r=>r.url().includes('/passages?section=Results&start='))
      await click('Inspect bytes')
      const {locator}=await (await located).json()
      const [a,z]=locator.utf8_bytes
      await page.getByLabel('Unique literal').fill('')
      await page.getByLabel('Start byte',{exact:true}).fill(String(a))
      await page.getByLabel('End byte',{exact:true}).fill(String(z+Buffer.byteLength('\r\nNegative values indicate cooling.')))
      await click('Inspect bytes')
      await page.getByText(/2 highlighted regions/).waitFor()
      await page.waitForFunction(()=>document.querySelector('canvas')?.width>1000)
      await page.getByLabel('Start byte',{exact:true}).fill('')
      await page.getByLabel('End byte',{exact:true}).fill('')
      await page.getByLabel('Unique literal').fill('−2')
      await require('./page_view.cjs')(page,click,locator.box)
      await page.locator('canvas[aria-label*="Selected text: −2"]').waitFor()
      await page.waitForFunction(()=>document.querySelector('canvas')?.width>1000)
      await page.locator('#reader').evaluate(node=>node.scrollIntoView({block:'start'}))
      assert.ok(!(await page.locator('#reader pre').first().innerText()).includes('FIELD NOTES'))
      await click('Screening')
      await page.locator('#queue').getByText('Plot B reported no noon difference.').waitFor()
      await page.locator('#queue').getByText(/Earlier snapshot · exclude · wrong setting/).waitFor()
      assert.equal(await page.locator('#reader mark').textContent(),'[ −2 ]')
      await shot('table')
      await page.locator('#queue select').selectOption('Findings to compare')
      assert.equal(await page.locator('#queue .queue-row').count(),1)
      await page.locator('#queue select').selectOption('All records')
      await click('Back to results')
      await page.getByText('Table cell ·',{exact:false}).click()
      for(const [key,value] of Object.entries({table:'Table 1',caption:'Table 1. Noon measurements, shade minus control',row:'Plot A',column:'Noon difference (C)',unit:'C','Reviewer note':'Negative means cooling','Printed footnote (optional)':'Positive values indicate cooling.'}))await page.getByLabel(key,{exact:true}).fill(value)
      await click('I compared these words in context')
      await page.getByText(/Check the row, header, sign/).waitFor()
      assert.equal(await page.locator('#reader').getByText(/Verified quotation/).count(),0)
      await page.getByLabel('Printed footnote (optional)').fill('Negative values indicate cooling.')
      await click('I compared these words in context')
      await page.getByText(/Verified quotation · owner/).waitFor()
      await page.getByText('Printed footnote · Negative values indicate cooling.').waitFor()
      await page.getByText('Reviewer note · Negative means cooling').waitFor()
      await click('Screening')
      await page.locator('#queue .current').getByText('Decide',{exact:true}).click()
      await page.getByLabel('Stage',{exact:true}).selectOption('full text')
      await page.getByLabel('Decision',{exact:true}).selectOption('include')
      await page.getByLabel('Details',{exact:true}).fill('Outdoor measurement with a comparison.')
      await click('Save decision')
      await page.locator('#queue').getByText(/^1 of \d+ reviewed$/).waitFor()
      await page.locator('#queue .current').getByText(/full text · Outdoor measurement/).waitFor()
      await page.locator('#queue select').selectOption('No decision yet')
      assert.equal(await page.locator('#queue .current').count(),0)
      await click('Back to results')
      assert.equal(await page.locator('#reader mark').textContent(),'[ −2 ]')
    }
    await page.setViewportSize({width:320,height:760})
    assert.ok(await page.evaluate(()=>document.documentElement.scrollWidth<=320),'narrow overflow')
    const actions=page.getByRole('group',{name:'Edition actions'})
    await actions.getByRole('button',{name:'Record decision'}).waitFor()
    assert.ok(await actions.evaluate(node=>{
      const rects=Array.from(node.children,b=>b.getBoundingClientRect())
      return rects.every((a,i)=>rects.slice(i+1).every(b=>b.left>=a.right+4||b.top>=a.bottom+4))
    }),'Keep gaps between edition actions')
    await page.emulateMedia({colorScheme:'dark'})
    const contrast=await page.locator('#list button[aria-pressed=true]').evaluate(button=>{
      const luminance=rgb=>rgb.match(/[0-9]+/g).slice(0,3).map(x=>Number(x)/255)
        .map(x=>x<=.04045?x/12.92:((x+.055)/1.055)**2.4)
        .reduce((v,x,i)=>v+x*[.2126,.7152,.0722][i],0)
      const base=luminance(getComputedStyle(button).backgroundColor)
      return [...button.children].map(el=>{
        const ink=luminance(getComputedStyle(el).color)
        return (Math.max(base,ink)+.05)/(Math.min(base,ink)+.05)
      })
    })
    assert.ok(contrast.every(value=>value>=4.5),'selected text contrast '+contrast.join(','))
    if(fs.existsSync('bin/lite-pdf')){
      await page.locator('#reader canvas').waitFor()
      await page.locator('#reader').getByText('· this passage only',{exact:true}).waitFor()
      assert.doesNotMatch(await page.locator('#reader').innerText(),/visual review required|check the page before confirming/)
      await page.getByRole('button',{name:'Enlarge region'}).press('Enter')
      await page.locator('#reader mark').evaluate(node=>{
        node.closest('blockquote').previousElementSibling.scrollIntoView({block:'start'})
        scrollBy(0,-16)
      })
    }
    await shot('narrow')
    await page.focus('#query')
    await page.keyboard.press('Tab')
    assert.equal(await page.evaluate(()=>document.activeElement.id),'method')
    await page.fill('#query','nosuchphrase')
    await page.selectOption('#method','literal')
    await click('Search locally')
    await page.getByText('No local matches').waitFor()
    await click('Simulate discovery')
    await page.getByLabel(/Confirm one CC0 synthetic JATS/).check()
    await click('Preview selected routes')
    await page.getByText('Local matches',{exact:true}).waitFor()
    await page.getByText(/At most 48 metadata attempts/).waitFor()
    await page.locator('#panel summary').filter({hasText:'openalex · search'}).click()
    await page.getByText(/Search is skipped unless enough units are verified/).waitFor()
    await click('Run simulation')
    await page.locator('#panel h2').filter({hasText:'Provisional results'}).waitFor()
    await page.locator('#panel summary').filter({hasText:'openalex · resolve · page 1'}).waitFor()
    assert.ok(await page.evaluate(()=>document.documentElement.scrollWidth<=320),'progress overflow')
    await page.locator('#modal').waitFor({state:'hidden',timeout:20000})
    await page.getByText(/Searched selected sources/).waitFor()
    await page.locator('#list button').filter({hasText:'pmc ·'}).first().click()
    await page.getByText('Locate another passage').click()
    await page.getByLabel('Section heading').fill('Results')
    await click('Inspect bytes')
    await page.locator('mark').filter({hasText:'2 C in plot A'}).waitFor()
    await page.locator('#reader summary').filter({hasText:'Why here?'}).click()
    await page.getByText('Family rank contributions').waitFor()
    await page.locator('#reader').getByText(/^Matched title, body · BM25/).waitFor()
    await page.locator('#reader summary').filter({hasText:'jats lookup'}).click()
    await page.locator('#reader code').filter({hasText:'article/front/article-meta'}).first().waitFor()
    await click('Original result lists')
    await page.locator('#panel summary').filter({hasText:'crossref · en · provider order'}).click()
    await page.locator('#panel details[open] button').filter({hasText:'#2 · No noon temperature difference'}).click()
    await page.locator('#reader h2').filter({hasText:'plot B'}).waitFor()
    await require('./calendar.cjs')(page,click)
    if(process.env.LITE_THREAD==='1'){
      await page.setViewportSize({width:1390,height:1050})
      await page.locator('#lanes button').filter({hasText:'Discussion'}).click()
      await page.locator('#list button').filter({hasText:'Shade canopy field readings'}).first().click()
      await click('Preview thread context')
      await page.getByText(/Five seconds reserved/).waitFor()
      await click('Confirm simulated reads')
      await page.getByRole('button',{name:'Resume missing context'}).waitFor({timeout:70000})
      await page.getByText(/^[0-9]+ visited · [0-9]+ pending/).waitFor()
      await shot('frontier')
      await click('Resume missing context')
      await page.getByText(/Already used [1-9][0-9]? of 16/).waitFor()
      await click('Confirm simulated reads')
      await page.getByText(/^16 visited · 0 pending/).waitFor({timeout:42000})
      await page.getByText(/16 visited · 0 pending · 16 starts/).waitFor()
      await page.getByText('Context requests and gaps').click()
      await page.getByText(/^16 · https:.*\/item\/716\.json$/).waitFor()
      await page.getByText('Resumable IDs · none').waitFor()
      console.log('Paced thread continuation passed')
    }
    assert.equal(external,0)
    assert.deepEqual(errors,[])
    console.log('Browser passed · keyboard, 320px, history, denied external routes and identical canonical file')
  }finally{await browser.close()}
}
main().catch(e=>{console.error(e);process.exitCode=1}).finally(async()=>{
 if(app.exitCode===null){app.kill();await once(app,'exit')}
 fs.rmSync(dir,{recursive:true,force:true})
})
