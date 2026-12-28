# Transcribes audio files, to check the spoken words
import sys,numpy as np,soundfile as sf
from faster_whisper import WhisperModel
m=WhisperModel('small',device='cpu',compute_type='int8',cpu_threads=8)
for f in sys.argv[1:]:
    a,sr=sf.read(f,dtype='float32'); a=a.mean(1) if a.ndim>1 else a
    n=int(len(a)*16000/sr); b=np.interp(np.arange(n)*sr/16000,np.arange(len(a)),a).astype('float32')
    s,_=m.transcribe(b,language='fr'); print(f.split('/')[-1],round(len(a)/sr,2),sr,' '.join(x.text.strip() for x in s),flush=True)
