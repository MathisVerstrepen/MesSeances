# Pitch range of a voice (autocorrelation), to compare how much two takes overact
import sys,numpy as np,soundfile as sf
def f0(a,sr):
    w=int(.04*sr);h=int(.01*sr);o=[];R=np.sqrt((a**2).mean())
    for i in range(0,len(a)-w,h):
        x=a[i:i+w];x=x-x.mean()
        if np.sqrt((x**2).mean())<.35*R: continue
        n=2*w;X=np.fft.rfft(x*np.hanning(w),n);r=np.fft.irfft(np.abs(X)**2)[:w];r/=r[0]+1e-12
        lo,hi=int(sr/420),int(sr/90);k=lo+int(np.argmax(r[lo:hi]))
        if r[k]>.45:o.append(sr/k)
    return np.array(o)
for n in sys.argv[1:]:
    a,sr=sf.read(n);a=a.mean(1) if a.ndim>1 else a;p=12*np.log2(f0(a,sr)/100);q=np.percentile(p,[5,95]);print(n.split('/')[-1],f'range {q[1]-q[0]:.1f} semitones, standard deviation {p.std():.1f}')
