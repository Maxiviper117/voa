---- MODULE NativeClipboard ----
EXTENDS Naturals, FiniteSets
CONSTANT Mode
VARIABLES focus, epoch, version, pending, owner, capturedEpoch, capturedVersion, req, op, count, edits, violation
vars == <<focus,epoch,version,pending,owner,capturedEpoch,capturedVersion,req,op,count,edits,violation>>
Init == /\ focus=1 /\ epoch=0 /\ version=0 /\ pending=0 /\ owner=0
        /\ capturedEpoch=0 /\ capturedVersion=0 /\ req=0 /\ op=0
        /\ count=0 /\ edits=0 /\ violation=FALSE
Active == count<6
Focus(i) == /\ Active /\ i \in {1,2} /\ i # focus
            /\ focus'=i /\ epoch'=epoch+1 /\ pending'=(IF Mode=1 THEN pending ELSE 0)
            /\ count'=count+1 /\ UNCHANGED <<version,owner,capturedEpoch,capturedVersion,req,op,edits,violation>>
Edit == /\ Active /\ version'=version+1 /\ count'=count+1
        /\ UNCHANGED <<focus,epoch,pending,owner,capturedEpoch,capturedVersion,req,op,edits,violation>>
Start(kind) == /\ Active /\ kind \in {1,2} \* paste or cut
               /\ req'=req+1 /\ pending'=req' /\ owner'=focus
               /\ capturedEpoch'=epoch /\ capturedVersion'=version /\ op'=kind /\ count'=count+1
               /\ UNCHANGED <<focus,epoch,version,edits,violation>>
Valid(id,ok) == /\ id=pending /\ pending # 0 /\ owner=focus /\ capturedEpoch=epoch /\ capturedVersion=version /\ ok
Mutant(id,ok) == /\ pending # 0
                 /\ (id=pending \/ Mode=2)
                 /\ owner=focus
                 /\ (capturedEpoch=epoch \/ Mode=1)
                 /\ (capturedVersion=version \/ Mode=3)
                 /\ (ok \/ (Mode=4 /\ op=2))
Complete(id,ok) == /\ Active /\ id \in 1..req /\ ok \in BOOLEAN
                   /\ LET apply == Mutant(id,ok) IN
                      /\ edits'=(IF apply THEN edits+1 ELSE edits)
                      /\ violation'=(violation \/ (apply /\ ~Valid(id,ok)))
                   /\ pending'=(IF id=pending THEN 0 ELSE pending) /\ count'=count+1
                   /\ UNCHANGED <<focus,epoch,version,owner,capturedEpoch,capturedVersion,req,op>>
Next == (\E i \in {1,2}:Focus(i) \/ Start(i)) \/ Edit \/ (\E id \in 1..req,ok \in BOOLEAN:Complete(id,ok)) \/ (~Active /\ UNCHANGED vars)
Spec == Init /\ [][Next]_vars
Correct == ~violation
====
