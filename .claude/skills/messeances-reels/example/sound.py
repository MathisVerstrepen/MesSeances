# Music, effects and voice: writes sound.wav. Never saturate the voice (tanh or similar).
import numpy as np,json,wave
T=json.load(open('timing.json'));D=json.load(open('screenings.json'));sr=44100;N=int(T['end']*sr);m=np.zeros(N);h=np.zeros(N);r=np.random.default_rng(1)
def add(t,x,g=1):
    i=int(t*sr);n=min(len(x),N-i)
    if n>0:m[i:i+n]+=g*x[:n]
def addh(t,x,g=1):
    i=int(t*sr);n=min(len(x),N-i)
    if n>0:h[i:i+n]+=g*x[:n]
def tt(d):return np.arange(int(d*sr))/sr
def kick():t=tt(.28);return np.sin(2*np.pi*(48*t+ 9*(1-np.exp(-t*28))))*np.exp(-t*14)
def hat():t=tt(.05);x=r.standard_normal(len(t));return np.diff(x,prepend=0)*np.exp(-t*90)
def tick(f):t=tt(.045);return np.sin(2*np.pi*f*t)*np.exp(-t*95)
def note(f,d):t=tt(d);return (np.sin(2*np.pi*f*t)+.35*np.sin(4*np.pi*f*t)+.12*np.sin(6*np.pi*f*t))*np.exp(-t*5)*np.minimum(1,t*200)
def whoosh():t=tt(.38);x=np.convolve(r.standard_normal(len(t)),np.ones(24)/24,'same');return x*np.sin(np.pi*t/.38)**2
def thud():t=tt(1.1);return np.sin(2*np.pi*(38*t+7*(1-np.exp(-t*18))))*np.exp(-t*4.2)+.25*r.standard_normal(len(t))*np.exp(-t*45)
b=60/112; bass=[55,55,65.41,49]
k=0
while k*b<T['end']-.6:
    t=k*b
    if not(T['z']-.05<=t<T['s3']):
        add(t,kick(),.55); addh(t+b/2,hat(),.07); add(t,note(bass[(k//4)%4]*2,b*.9),.16)
        if k%2: add(t+b/2,note(bass[(k//4)%4]*4,.3),.07)
    k+=1
for a,e,L,f0 in((T['a0'],T['a1'],D['sd'],900),(T['b0'],T['b1'],D['pa'],1150)):
    for i,(_,v) in enumerate(L): addh(a+(e-a)*(i/len(L))**.72,tick((f0+i*5) if (v or f0==900) else 420),.17)
for s in('s2','s3','s4','s5'): add(T[s]-.05,whoosh(),1.1)
add(T['z'],thud(),1.0)
for t,f in((T['q'],660),(T['e'],660)): add(t,note(f,.35),.3);add(t+.09,note(f*1.5,.4),.3)
for t,f in((T['c0'],392),(T['c1'],262)): add(t+.75,note(f,.6),.35)
fade=int(.7*sr);m[-fade:]*=np.linspace(1,0,fade)
import sys,soundfile as sf
V=json.load(open('segments.json'));v=np.zeros(N)
raw=[sf.read(f'segments/{k}.wav') for k in V]
G=.12/np.sqrt(np.mean(np.concatenate([a for a,_ in raw])**2))
for (a,r0),t in zip(raw,V.values()):
    assert r0==sr; i=int(t*sr);b=a[:N-i]*G;v[i:i+len(b)]+=b
def env(w,d):
    k=np.ones(int(w*sr))/int(w*sr);on=(np.convolve(np.abs(v),k,'same')>.003).astype(float);k=np.ones(int(d*sr))/int(d*sr);return np.convolve(on,k,'same')
g=env(.15,.25)
m=.42*m/np.abs(m+h).max();h=.42*h/max(1e-9,np.abs(h).max())*.45
o=m*(1-.75*g)+h*(1-g)+v;p=np.abs(o).max();print('peak',round(p,2),'voice peak',round(np.abs(v).max(),2));o*=min(1,.89/p)
sf.write('sound.wav',o,sr,subtype='PCM_24')
