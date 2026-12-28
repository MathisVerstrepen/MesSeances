# Cuts the take into 5 sentences and times the scenes on them: writes segments/, segments.json and timing.json.
# take.json: cuts = 4 instants between sentences (s), exact = indexes of cuts not to adjust,
#            figures = when the two figures of the chart are spoken, question = when the question appears on screen.
import json,os,numpy as np,soundfile as sf
C=json.load(open('take.json'));a,sr=sf.read(C['file']);a=a.mean(1) if a.ndim>1 else a
os.makedirs('segments',exist_ok=True)
w=int(.03*sr);e=np.sqrt(np.convolve(a**2,np.ones(w)/w,'same'));c=[0]
for n,b in enumerate(C['cuts']):
    i,j=int((b-.22)*sr),int((b+.12)*sr);k=int(b*sr) if n in C['exact'] else i+int(np.argmin(e[i:j]))
    d=20*np.log10(e[k]+1e-6);c.append(k);print('cut',b,'->',round(k/sr,2),f'{d:.0f} dB','' if d<-55 or n in C['exact'] else '  WARNING: this cut falls inside a sound')
c.append(len(a));seg=[];off=[]
for i in range(5):
    x=a[c[i]:c[i+1]];q=np.where(np.abs(x)>.012)[0];s0=max(0,q[0]-int(.03*sr));y=x[s0:min(len(x),q[-1]+int(.12*sr))].copy()
    f=int(.012*sr);y[:f]*=np.linspace(0,1,f);f=int((.06 if i in C['exact'] else .012)*sr);y[-f:]*=np.linspace(1,0,f)
    seg.append(y);off.append((c[i]+s0)/sr);sf.write(f'segments/{i+1}.wav',y,sr,subtype='PCM_24')
d=[len(y)/sr for y in seg];r=lambda x:round(float(x),2);m=C['figures']
T=dict(q=C['question']);V=[.15];T['s2']=r(V[0]+d[0]+.05);T['a0']=r(T['s2']+.35);T['a1']=r(T['a0']+1.9);T['z']=r(T['a1']+.35);V.append(T['z']+.03)
T['s3']=r(V[1]+d[1]+.25);V.append(T['s3']+.3);T['b0']=r(T['s3']+.5);T['b1']=r(T['b0']+2.1);T['s4']=r(max(V[2]+d[2]+.2,T['b1']+.5));V.append(T['s4']+.2)
T['c0']=r(V[3]+m[0]-off[3]);T['c1']=r(V[3]+m[1]-off[3]);T['s5']=r(max(V[3]+d[3]+.15,T['c1']+1.5));V.append(T['s5']+.15);T['e']=r(V[4]+d[4]*.5);T['end']=r(V[4]+d[4]+1)
json.dump(T,open('timing.json','w'));json.dump({str(i+1):r(v) for i,v in enumerate(V)},open('segments.json','w'));print(T)
