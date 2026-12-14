// SPDX-License-Identifier: Apache-2.0
// Render only project-owned figures. The route never opens a network socket.
'use strict'
const {chromium}=require('playwright')
const fs=require('node:fs')
const path=require('node:path')
const assert=require('node:assert/strict')
require('./artwork.cjs')
const dir='docs/assets'
const readme=fs.readFileSync('README.md','utf8')
const header=readme.match(/^<picture>[\s\S]*?<\/picture>/)[0]
const origin='https://docs.invalid'
const capture=process.env.FIGURE_CAPTURE
function checkFigure(){
  const problems=[]
  const texts=[...document.querySelectorAll('text')]
  function luminance(rgb){
    return rgb.match(/\d+/g).slice(0,3).map(x=>Number(x)/255)
      .map(x=>x<=.04045?x/12.92:((x+.055)/1.055)**2.4)
      .reduce((v,x,i)=>v+x*[.2126,.7152,.0722][i],0)
  }
  const root=document.querySelector('svg').getBoundingClientRect()
  const shapes=[...document.querySelectorAll('rect,path,circle,text')]
  const drawn=[]
  let min=1e3
  for(const txt of texts){
    const r=txt.getBoundingClientRect()
    const key=txt.textContent
    if(r.left<root.left||r.right>root.right||r.top<root.top||r.bottom>root.bottom)problems.push(key+' clipped')
    for(const other of drawn){
      const b=other.getBoundingClientRect()
      const w=Math.min(r.right,b.right)-Math.max(r.left,b.left)
      const h=Math.min(r.bottom,b.bottom)-Math.max(r.top,b.top)
      if(w>2&&h>Math.min(r.height,b.height)*.2)problems.push(key+' overlaps '+other.textContent)
    }
    const y=r.top+r.height*.5
    for(const x of [r.left+3,r.left+r.width*.5,r.right-3]){
      const under=shapes.filter(s=>{
        if(s===txt||s.tagName==='text'||s.getAttribute('fill')==='none')return false
        const point=new DOMPoint(x,y).matrixTransform(s.getScreenCTM().inverse())
        return s.isPointInFill(point)
      }).at(-1)
      if(!under||shapes.indexOf(under)>shapes.indexOf(txt)){
        problems.push(key+' obscured')
        continue
      }
      const a=luminance(getComputedStyle(txt).fill)
      const b=luminance(getComputedStyle(under).fill)
      const ratio=(Math.max(a,b)+.05)/(Math.min(a,b)+.05)
      min=Math.min(min,ratio)
      if(ratio<4.5)problems.push(key+' low contrast '+ratio.toFixed(1))
    }
    drawn.push(txt)
  }
  return {problems,min,count:drawn.length,width:root.width,height:root.height}
}
async function main(){
  const browser=await chromium.launch({channel:process.env.CHROME_CHANNEL||'chrome',args:['--disable-background-networking','--disable-sync','--disable-component-update']})
  try{
    const page=await browser.newPage({javaScriptEnabled:false,viewport:{width:1440,height:920}})
    const rejected=[]
    const files=fs.readdirSync(dir).filter(x=>x.endsWith('.svg'))
    const css='<style>html,body{margin:0}svg,img{display:block}img{width:100%;max-width:100%}</style>'
    await page.route('**/*',route=>{
      const u=new URL(route.request().url())
      if(u.origin===origin){
        if(u.pathname==='/')return route.fulfill({contentType:'text/html',body:css+header})
        const file=files.find(n=>u.pathname==='/'+dir+'/'+n)
        if(file)return route.fulfill({contentType:'image/svg+xml',body:fs.readFileSync(path.join(dir,file))})
      }
      rejected.push('unexpected resource')
      return route.abort()
    })
    let minimum=100,n=0
    for(const name of files){
      const raw=fs.readFileSync(path.join(dir,name),'utf8')
      assert.doesNotMatch(raw,/<(?:script|style|image|use|foreignObject|a)\b|href=|on[a-z]+=|url\(|<!DOCTYPE/i)
      await page.setContent(css+raw)
      const result=await page.evaluate(checkFigure)
      assert.deepEqual(result.problems,[],name+' / '+result.problems.join(' · '))
      if(name!=='flow.svg'&&!name.includes('narrow'))assert.deepEqual([result.width,result.height],[1440,420])
      n+=result.count
      minimum=Math.min(minimum,result.min)
    }
    for(const colorScheme of ['light','dark']){
      for(const [width,zoom] of [[1440,1],[960,1],[320,1],[1440,2],[640,2]]){
        // At 200% a fixed physical display has half as many CSS pixels.
        const cssWidth=width/zoom
        await page.setViewportSize({width:cssWidth,height:920})
        await page.emulateMedia({colorScheme})
        await page.goto(origin)
        const im=page.locator('picture img')
        const info=await im.evaluate(async el=>{
          await el.decode()
          const r=el.getBoundingClientRect()
          return {asset:el.currentSrc.split('/').pop(),width:r.width,height:r.height,natural:el.naturalWidth,overflow:document.documentElement.scrollWidth>innerWidth}
        })
        const small=cssWidth<=700
        const selected='litescholar-'+(small?'narrow-':'')+colorScheme+'.svg'
        assert.equal(info.asset,selected)
        assert.equal(info.overflow,false)
        assert.equal(info.width,cssWidth)
        assert.equal(info.natural,small?440:1440)
        assert.ok(Math.abs(info.height-info.width*(small?768/440:420/1440))<1)
        if(capture)await im.screenshot({path:path.join(capture,[colorScheme,width,zoom].join('-')+'.png')})
        await im.evaluate(el=>el.style.filter='grayscale(1)')
        const bw=await im.screenshot()
        assert.ok(bw.length>3000)
        if(capture)fs.writeFileSync(path.join(capture,[colorScheme,width,zoom,'gray'].join('-')+'.png'),bw)
      }
    }
    assert.deepEqual(rejected,[])
    console.log(files.length+' local figures · '+n+' text bounds · minimum contrast '+minimum.toFixed(2)+' · 10 size/theme cases and grayscale')
  }finally{await browser.close()}
}
main().catch(e=>{console.error(e);process.exitCode=1})
