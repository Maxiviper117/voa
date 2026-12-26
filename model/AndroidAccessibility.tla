---- MODULE AndroidAccessibility ----
EXTENDS Naturals
CONSTANT Mode
VARIABLES epoch,post,snapPost,revision,snapRev,nextId,id,checked,visibleChecked,referenceVisible,
          blocked,ready,queued,dispatched,validDispatch,barrier,toggles,refToggles,steps
vars == <<epoch,post,snapPost,revision,snapRev,nextId,id,checked,visibleChecked,referenceVisible,
          blocked,ready,queued,dispatched,validDispatch,barrier,toggles,refToggles,steps>>
Init == /\ epoch=1 /\ post=0 /\ snapPost=0 /\ revision=1 /\ snapRev=0
        /\ nextId=0 /\ id=0 /\ checked=TRUE /\ visibleChecked=TRUE /\ referenceVisible=TRUE
        /\ blocked=FALSE /\ ready=FALSE /\ queued= << 0,0,0 >> /\ dispatched=FALSE /\ validDispatch=FALSE
        /\ barrier=0 /\ toggles=0 /\ refToggles=0 /\ steps=0
Current == ready /\ ~blocked /\ id>0 /\ snapRev>0 /\ snapPost=post
Post == /\ steps<9 /\ ~blocked /\ post'=post+1 /\ ready'=TRUE
        /\ steps'=steps+1
        /\ UNCHANGED <<epoch,snapPost,revision,snapRev,nextId,id,checked,visibleChecked,referenceVisible,
                        blocked,queued,dispatched,validDispatch,barrier,toggles,refToggles>>
Publish == /\ steps<9 /\ ready /\ ~blocked
           /\ snapRev'=revision /\ snapPost'=post
           /\ id'=IF id=0 THEN (IF Mode=4 /\ nextId>0 THEN nextId ELSE nextId+1) ELSE id
           /\ nextId'=IF id=0 THEN nextId+1 ELSE nextId
           /\ visibleChecked'=checked /\ referenceVisible'=checked
           /\ barrier'=IF barrier<=revision THEN 0 ELSE barrier
           /\ steps'=steps+1
           /\ UNCHANGED <<epoch,post,revision,checked,blocked,ready,queued,dispatched,validDispatch,toggles,refToggles>>
QueueClick == /\ steps<9
              /\ (Current /\ queued[1]=0 /\ ~dispatched /\ (barrier=0 \/ Mode=3))
              /\ queued'= << epoch,id,snapRev >>
              /\ steps'=steps+1
              /\ UNCHANGED <<epoch,post,snapPost,revision,snapRev,nextId,id,checked,
                              visibleChecked,referenceVisible,blocked,ready,dispatched,validDispatch,barrier,toggles,refToggles>>
Dispatch == /\ steps<9 /\ queued[1]>0 /\ ~dispatched
            /\ LET valid == Current /\ queued= << epoch,id,snapRev >>
               IN /\ validDispatch'=valid /\ dispatched'=(valid \/ (Mode=1 /\ queued[1]#epoch) \/ (Mode=5 /\ Current /\ queued[3]#snapRev))
                  /\ queued'=IF dispatched' THEN queued ELSE << 0,0,0 >>
            /\ steps'=steps+1
            /\ UNCHANGED <<epoch,post,snapPost,revision,snapRev,nextId,id,checked,
                            visibleChecked,referenceVisible,blocked,ready,barrier,toggles,refToggles>>
Actor == /\ steps<9 /\ dispatched
         /\ LET valid == validDispatch /\ queued[3]=revision /\ barrier=0
                 apply == valid \/ (Mode=1 /\ ~validDispatch) \/ (Mode=3 /\ barrier#0) \/ (Mode=5 /\ queued[3]#revision)
            IN /\ checked'=IF apply THEN ~checked ELSE checked
               /\ revision'=IF apply THEN revision+1 ELSE revision
               /\ toggles'=IF apply THEN toggles+1 ELSE toggles
               /\ refToggles'=IF valid THEN refToggles+1 ELSE refToggles
               /\ visibleChecked'=IF Mode=2 /\ apply THEN ~visibleChecked ELSE visibleChecked
               /\ barrier'=IF apply THEN revision+1 ELSE barrier
         /\ queued'= << 0,0,0 >> /\ dispatched'=FALSE /\ validDispatch'=FALSE /\ steps'=steps+1
         /\ UNCHANGED <<epoch,post,snapPost,snapRev,nextId,id,blocked,ready,referenceVisible>>
OtherUpdate == /\ steps<9 /\ ~blocked
               /\ revision'=revision+1 /\ checked'=~checked /\ steps'=steps+1
               /\ UNCHANGED <<epoch,post,snapPost,snapRev,nextId,id,visibleChecked,referenceVisible,blocked,
                               ready,queued,dispatched,validDispatch,barrier,toggles,refToggles>>
Retire == /\ steps<9 /\ epoch<3
          /\ epoch'=epoch+1 /\ id'=0 /\ ready'=FALSE /\ blocked'=TRUE
          /\ snapRev'=0 /\ snapPost'=0 /\ barrier'=0
          /\ queued'=IF dispatched \/ Mode=1 THEN queued ELSE << 0,0,0 >>
          /\ UNCHANGED <<dispatched,validDispatch>>
          /\ steps'=steps+1
          /\ UNCHANGED <<post,revision,nextId,checked,visibleChecked,referenceVisible,toggles,refToggles>>
Gain == /\ steps<9 /\ blocked
        /\ blocked'=FALSE /\ steps'=steps+1
        /\ UNCHANGED <<epoch,post,snapPost,revision,snapRev,nextId,id,checked,visibleChecked,referenceVisible,
                        ready,queued,dispatched,validDispatch,barrier,toggles,refToggles>>
Next == Post \/ Publish \/ QueueClick \/ Dispatch \/ Actor \/ OtherUpdate \/ Retire \/ Gain \/ (steps=9 /\ UNCHANGED vars)
Spec == Init /\ [][Next]_vars
Correct == /\ toggles=refToggles
           /\ (id>0 => id=nextId)
           /\ (~Current \/ snapRev#revision \/ checked=visibleChecked)
           /\ (barrier=0 \/ queued[1]=0)
           /\ (~dispatched \/ queued[1]>0)
           /\ (~blocked \/ (id=0 /\ ~ready /\ (queued[1]=0 \/ dispatched)))
           /\ visibleChecked=referenceVisible
====
