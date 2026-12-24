---- MODULE GlyphCacheLifetime ----
EXTENDS Naturals
CONSTANT Mode
VARIABLES phase,cache,lut,epoch,lease,linear,dispatched,fenced,valid,shown
vars == <<phase,cache,lut,epoch,lease,linear,dispatched,fenced,valid,shown>>
Init == /\ phase="idle" /\ cache=0 /\ lut=FALSE /\ epoch=0 /\ lease=0
        /\ linear=FALSE /\ dispatched=FALSE /\ fenced=FALSE /\ valid=FALSE /\ shown=0
UploadCache == /\ phase="idle" /\ cache=0 /\ cache'=1
               /\ UNCHANGED <<phase,lut,epoch,lease,linear,dispatched,fenced,valid,shown>>
Begin(m) == /\ phase="idle" /\ (cache=1 \/ Mode=1) /\ epoch<2
            /\ phase'="prepare" /\ epoch'=epoch+1 /\ lease'=cache /\ linear'=m
            /\ dispatched'=FALSE /\ fenced'=FALSE /\ valid'=FALSE
            /\ UNCHANGED <<cache,lut,shown>>
UploadLUT == /\ phase="prepare" /\ linear /\ ~lut /\ lut'=TRUE
             /\ UNCHANGED <<phase,cache,epoch,lease,linear,dispatched,fenced,valid,shown>>
Dispatch == /\ phase="prepare" /\ (~linear \/ lut \/ Mode=2)
            /\ phase'="compute" /\ dispatched'=TRUE
            /\ UNCHANGED <<cache,lut,epoch,lease,linear,fenced,valid,shown>>
Fence == /\ phase="compute" /\ phase'="fenced" /\ fenced'=TRUE
         /\ UNCHANGED <<cache,lut,epoch,lease,linear,dispatched,valid,shown>>
Publish == /\ (phase="fenced" \/ (phase="compute" /\ Mode=3))
           /\ phase'="idle" /\ valid'=TRUE /\ shown'=epoch
           /\ UNCHANGED <<cache,lut,epoch,lease,linear,dispatched,fenced>>
Fail == /\ phase \in {"prepare","compute","fenced"} /\ phase'="idle" /\ valid'=FALSE
        /\ UNCHANGED <<cache,lut,epoch,lease,linear,dispatched,fenced,shown>>
Mutate == /\ Mode=4 /\ phase# "idle" /\ cache=1 /\ cache'=2
          /\ UNCHANGED <<phase,lut,epoch,lease,linear,dispatched,fenced,valid,shown>>
Next == UploadCache \/ (\E m \in BOOLEAN:Begin(m)) \/ UploadLUT
        \/ Dispatch \/ Fence \/ Publish \/ Fail \/ Mutate
        \/ (phase="idle" /\ epoch=2 /\ UNCHANGED vars)
Spec == Init /\ [][Next]_vars
Safe == /\ (phase# "idle" => (cache=1 /\ cache=lease /\ ~valid))
        /\ (phase \in {"compute","fenced"} => (dispatched /\ (~linear \/ lut)))
        /\ (valid => (cache=lease /\ cache=1 /\ phase="idle" /\ dispatched /\ fenced /\ shown=epoch /\ (~linear \/ lut)))
====
