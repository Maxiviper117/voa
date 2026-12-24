---- MODULE GPUCrossings ----
EXTENDS Naturals, FiniteSets
CONSTANT Mode
Rows == 1..3
Capacity == 3
VARIABLES phase, epoch, allocated, offsets, lengths, done, overflow, fenced, valid, shown
vars == <<phase,epoch,allocated,offsets,lengths,done,overflow,fenced,valid,shown>>
Zeros == [r \in Rows |-> 0]
Init == /\ phase="idle" /\ epoch=0 /\ allocated=0
        /\ offsets=Zeros /\ lengths=Zeros /\ done={} /\ overflow=FALSE
        /\ fenced=FALSE /\ valid=FALSE /\ shown=0
Begin == /\ phase="idle" /\ epoch<2
         /\ phase'="flatten" /\ epoch'=epoch+1 /\ allocated'=0
         /\ offsets'=Zeros /\ lengths'=Zeros /\ done'={}
         /\ overflow'=FALSE /\ fenced'=FALSE /\ valid'=FALSE
         /\ UNCHANGED shown
FlattenBarrier == /\ phase="flatten" /\ phase'="bins"
                  /\ UNCHANGED <<epoch,allocated,offsets,lengths,done,overflow,fenced,valid,shown>>
Reserve(r,n) ==
    /\ phase="bins" /\ r \notin done /\ n \in 1..2
    /\ done'=done\cup{r}
    /\ IF allocated+n>Capacity
       THEN /\ overflow'=TRUE /\ UNCHANGED <<allocated,offsets,lengths>>
       ELSE /\ offsets'=[offsets EXCEPT ![r]=allocated]
            /\ lengths'=[lengths EXCEPT ![r]=n]
            /\ allocated'=IF Mode=1 THEN allocated ELSE allocated+n
            /\ UNCHANGED overflow
    /\ UNCHANGED <<phase,epoch,fenced,valid,shown>>
BinBarrier == /\ phase="bins" /\ (done=Rows \/ Mode=2)
              /\ phase'="raster"
              /\ UNCHANGED <<epoch,allocated,offsets,lengths,done,overflow,fenced,valid,shown>>
Fence == /\ phase="raster" /\ phase'="fenced" /\ fenced'=TRUE
         /\ UNCHANGED <<epoch,allocated,offsets,lengths,done,overflow,valid,shown>>
Publish == /\ (phase="fenced" \/ (phase="raster" /\ Mode=4))
           /\ (~overflow \/ Mode=3)
           /\ phase'="idle" /\ valid'=TRUE /\ shown'=epoch
           /\ UNCHANGED <<epoch,allocated,offsets,lengths,done,overflow,fenced>>
Reject == /\ phase="fenced" /\ overflow /\ phase'="idle" /\ valid'=FALSE
          /\ UNCHANGED <<epoch,allocated,offsets,lengths,done,overflow,fenced,shown>>
Next == Begin \/ FlattenBarrier \/ (\E r \in Rows,n \in 1..2:Reserve(r,n))
        \/ BinBarrier \/ Fence \/ Publish \/ Reject
        \/ (phase="idle" /\ epoch=2 /\ UNCHANGED vars)
Spec == Init /\ [][Next]_vars
Safe == /\ allocated<=Capacity
        /\ \A r \in Rows: offsets[r]+lengths[r]<=Capacity
        /\ \A r,s \in Rows: (r#s /\ lengths[r]>0 /\ lengths[s]>0) =>
               (offsets[r]+lengths[r]<=offsets[s] \/ offsets[s]+lengths[s]<=offsets[r])
        /\ (phase \in {"raster","fenced"} => done=Rows)
        /\ (valid => (phase="idle" /\ fenced /\ ~overflow /\ done=Rows /\ shown=epoch))
====
