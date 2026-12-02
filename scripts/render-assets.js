// Renders PNG/ICO-source icons from assets/*.svg. Run from assets/: node ../scripts/render-assets.js
const {chromium}=require('playwright');const fs=require('fs');
(async()=>{const b=await chromium.launch();const p=await b.newPage();
const mark=fs.readFileSync('logo-mark.svg','utf8');
async function shot(html,w,h,out){await p.setViewportSize({width:w,height:h});await p.setContent(`<html><body style="margin:0">${html}</body></html>`);await p.screenshot({path:out,omitBackground:true});}
for(const [s,o] of [[180,'apple-touch-icon.png'],[192,'icon-192.png'],[512,'icon-512.png'],[16,'f16.png'],[32,'f32.png'],[48,'f48.png']]){
 const bg = o.startsWith('apple')?'background:#fff;':'';
 await shot(`<div style="${bg}width:${s}px;height:${s}px">${mark.replace('<svg','<svg width="'+s+'" height="'+s+'"')}</div>`,s,s,o);}
// maskable: full-bleed indigo bg, mark at 60% in safe zone
await shot(`<div style="width:512px;height:512px;background:#5B5BF7;display:flex;align-items:center;justify-content:center">${mark.replace('fill="#5B5BF7"','fill="#FFFFFF"').replace(/fill="#fff"/g,'fill="#5B5BF7"').replace('<svg','<svg width="320" height="320"')}</div>`,512,512,'icon-maskable-512.png');
// preview sheet
await p.setViewportSize({width:900,height:420});
await p.setContent(`<html><body style="margin:0;font-family:sans-serif"><div style="padding:20px;background:#fff">${fs.readFileSync('logo.svg','utf8').replace('<svg','<svg width="390"')} <img src="data:image/png;base64,${fs.readFileSync('f16.png').toString('base64')}" style="margin-left:20px"> <img src="data:image/png;base64,${fs.readFileSync('f32.png').toString('base64')}"> <img src="data:image/png;base64,${fs.readFileSync('f16.png').toString('base64')}" width=64 style="image-rendering:pixelated"></div><div style="padding:20px;background:#0F1020">${fs.readFileSync('logo-dark.svg','utf8').replace('<svg','<svg width="390"')} <img src="data:image/png;base64,${fs.readFileSync('icon-maskable-512.png').toString('base64')}" width=96 style="border-radius:50%"></div></body></html>`);
await p.screenshot({path:'/tmp/claude-0/preview.png'});await b.close();})();
