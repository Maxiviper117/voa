---- MODULE DynamicPipeline ----
EXTENDS Naturals, FiniteSets
CONSTANT Mode
Workers == 1..2
Jobs == 1..3
VARIABLES phase, epoch, source, lease, owned, claimed, done, masks, pixels, shown
vars == <<phase,epoch,source,lease,owned,claimed,done,masks,pixels,shown>>
EmptyOwners == [w \in Workers |-> 0]
Init == /\ phase="idle" /\ epoch=0 /\ source=0 /\ lease=FALSE
        /\ owned=EmptyOwners /\ claimed={} /\ done={}
        /\ masks=[j \in Jobs |-> 0]
        /\ pixels=[j \in Jobs |-> 0] /\ shown=0
Begin == /\ phase="idle" /\ epoch<2
         /\ phase'="compile" /\ epoch'=epoch+1 /\ source'=epoch+1 /\ lease'=TRUE
         /\ owned'=EmptyOwners /\ claimed'={} /\ done'={}
         /\ UNCHANGED <<masks,pixels,shown>>
Claim(w,j) == /\ phase \in {"compile","paint"} /\ owned[w]=0
              /\ (j \notin claimed \/ Mode=3)
              /\ owned'=[owned EXCEPT ![w]=j] /\ claimed'=claimed\cup{j}
              /\ UNCHANGED <<phase,epoch,source,lease,done,masks,pixels,shown>>
Finish(w) == /\ phase \in {"compile","paint"} /\ owned[w]#0
             /\ LET j == owned[w] IN
                 /\ done'=done\cup{j}
                 /\ masks'=IF phase="compile" THEN [masks EXCEPT ![j]=source] ELSE masks
                 /\ pixels'=IF phase="paint" THEN [pixels EXCEPT ![j]=IF \A k \in Jobs:masks[k]=epoch THEN epoch ELSE 99] ELSE pixels
             /\ owned'=[owned EXCEPT ![w]=0]
             /\ UNCHANGED <<phase,epoch,source,lease,claimed,shown>>
StartPaint == /\ phase="compile" /\ (done=Jobs \/ Mode=1) /\ owned=EmptyOwners
              /\ phase'="paint" /\ claimed'={} /\ done'={}
              /\ UNCHANGED <<epoch,source,lease,owned,masks,pixels,shown>>
Present == /\ phase="paint" /\ (done=Jobs \/ Mode=2) /\ owned=EmptyOwners
           /\ phase'="idle" /\ lease'=FALSE /\ shown'=epoch
           /\ UNCHANGED <<epoch,source,owned,claimed,done,masks,pixels>>
Mutate == /\ Mode=4 /\ lease /\ source'=epoch+1
          /\ UNCHANGED <<phase,epoch,lease,owned,claimed,done,masks,pixels,shown>>
Next == Begin \/ (\E w \in Workers,j \in Jobs:Claim(w,j)) \/ (\E w \in Workers:Finish(w))
        \/ StartPaint \/ Present \/ Mutate \/ (phase="idle" /\ epoch=2 /\ UNCHANGED vars)
Spec == Init /\ [][Next]_vars
Safe == /\ (phase="idle" => (~lease /\ owned=EmptyOwners /\ \A j \in Jobs:pixels[j]=shown))
        /\ (phase#"idle" => (lease /\ source=epoch))
        /\ (phase="paint" => \A j \in Jobs:masks[j]=epoch)
        /\ (owned[1]#0 => owned[1]#owned[2])
====
