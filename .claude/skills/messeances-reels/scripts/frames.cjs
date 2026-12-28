// node frames.cjs <output folder> <first> <last> <step> <mode>, run from the Reel folder by render.sh
const {chromium}=require(process.env.REEL_NODE_MODULES+'/playwright-core');
const [,,out,from,to,step,mode]=process.argv;(async()=>{const b=await chromium.launch({channel:'chrome'});const p=await b.newPage({viewport:{width:1080,height:1920}});await p.goto('file://'+process.cwd()+'/reel.html');await p.evaluate(()=>Promise.all([document.fonts.ready,...[...document.images].map(i=>i.decode())]));
for(let i=+from;i<+to;i+=+step){const t=mode==='s'?i/10:i/30;await p.evaluate(t=>{render(t);return new Promise(r=>requestAnimationFrame(()=>r()))},t);await p.screenshot({path:`${out}/${String(i).padStart(4,'0')}.jpg`,type:'jpeg',quality:93})}await b.close()})()
