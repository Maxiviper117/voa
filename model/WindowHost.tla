---- MODULE WindowHost ----
EXTENDS Naturals, Sequences
CONSTANT Mode
Events == <<1,2,3>>
VARIABLES queue, delivered, nextId, armed, depth, dirty, suspended, wake, closing, closed
vars == <<queue,delivered,nextId,armed,depth,dirty,suspended,wake,closing,closed>>
Init == /\ queue = <<>> /\ delivered = <<>> /\ nextId=1
        /\ armed=FALSE /\ depth=0 /\ dirty=TRUE /\ suspended=FALSE
        /\ wake=FALSE /\ closing=FALSE /\ closed=FALSE
Active == ~closing /\ ~closed
Receive == /\ Active /\ nextId<=Len(Events)
           /\ queue'=Append(queue,Events[nextId]) /\ nextId'=nextId+1
           /\ UNCHANGED <<delivered,armed,depth,dirty,suspended,wake,closing,closed>>
Pump == /\ Active /\ Len(queue)>0
        /\ queue'=IF Mode=1 THEN Tail(queue) ELSE queue
        /\ UNCHANGED <<delivered,nextId,armed,depth,dirty,suspended,wake,closing,closed>>
Deliver == /\ Active /\ depth=0 /\ Len(queue)>0
           /\ delivered'=Append(delivered,Head(queue)) /\ queue'=Tail(queue)
           /\ UNCHANGED <<nextId,armed,depth,dirty,suspended,wake,closing,closed>>
Arm == /\ Active /\ ~armed /\ armed'=TRUE
       /\ UNCHANGED <<queue,delivered,nextId,depth,dirty,suspended,wake,closing,closed>>
Disarm == /\ armed /\ depth=0 /\ armed'=FALSE
          /\ UNCHANGED <<queue,delivered,nextId,depth,dirty,suspended,wake,closing,closed>>
Expose == /\ Active /\ dirty'=TRUE
          /\ UNCHANGED <<queue,delivered,nextId,armed,depth,suspended,wake,closing,closed>>
Begin == /\ Active /\ armed /\ (depth=0 \/ (Mode=2 /\ depth=1))
         /\ (~suspended \/ Mode=3) /\ (dirty \/ wake)
         /\ depth'=depth+1 /\ dirty'=FALSE
         /\ UNCHANGED <<queue,delivered,nextId,armed,suspended,wake,closing,closed>>
Finish == /\ depth>0 /\ depth'=depth-1
          /\ UNCHANGED <<queue,delivered,nextId,armed,dirty,suspended,wake,closing,closed>>
Suspend == /\ Active /\ depth=0 /\ ~suspended /\ suspended'=TRUE
           /\ UNCHANGED <<queue,delivered,nextId,armed,depth,dirty,wake,closing,closed>>
Restore == /\ Active /\ suspended /\ suspended'=FALSE /\ dirty'=TRUE
           /\ UNCHANGED <<queue,delivered,nextId,armed,depth,wake,closing,closed>>
Post == /\ (~closed \/ Mode=4) /\ ~wake /\ wake'=TRUE
        /\ UNCHANGED <<queue,delivered,nextId,armed,depth,dirty,suspended,closing,closed>>
Consume == /\ ~closed /\ wake /\ wake'=FALSE
           /\ UNCHANGED <<queue,delivered,nextId,armed,depth,dirty,suspended,closing,closed>>
RequestClose == /\ Active /\ depth=0 /\ closing'=TRUE
                /\ UNCHANGED <<queue,delivered,nextId,armed,depth,dirty,suspended,wake,closed>>
Destroy == /\ closing /\ ~closed /\ depth=0 /\ closed'=TRUE
           /\ armed'=FALSE /\ wake'=FALSE
           /\ UNCHANGED <<queue,delivered,nextId,depth,dirty,suspended,closing>>
Next == Receive \/ Pump \/ Deliver \/ Arm \/ Disarm \/ Expose \/ Begin \/ Finish \/ Suspend \/ Restore \/ Post \/ Consume \/ RequestClose \/ Destroy \/ (closed /\ UNCHANGED vars)
Spec == Init /\ [][Next]_vars
Correct == /\ delivered \o queue=SubSeq(Events,1,nextId-1)
           /\ depth<=1
           /\ (depth>0 => armed /\ ~suspended /\ ~closing /\ ~closed)
           /\ (closed => ~wake /\ ~armed /\ depth=0)
====
