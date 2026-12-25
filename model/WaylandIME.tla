---- MODULE WaylandIME ----
EXTENDS Naturals, FiniteSets
CONSTANT Mode
VARIABLES gen, entered, serial, history, private, pending, mismatch, queued, flight,
          desired, sent, writes, expected, wire, expectedWire
vars == <<gen,entered,serial,history,private,pending,mismatch,queued,flight,
          desired,sent,writes,expected,wire,expectedWire>>
MaxSerial == 4
EmptyHistory == [i \in 0..MaxSerial |-> 0]
Init == /\ gen=1 /\ entered=FALSE /\ serial=0 /\ history=EmptyHistory
        /\ private=TRUE /\ pending=0 /\ mismatch=FALSE /\ queued=0 /\ flight=FALSE
        /\ desired=0 /\ sent=0 /\ writes=0 /\ expected=0 /\ wire=0 /\ expectedWire=0
Enter == /\ ~entered /\ serial<MaxSerial
         /\ entered'=TRUE /\ serial'=serial+1 /\ history'=[EmptyHistory EXCEPT ![serial+1]=gen]
         /\ sent'=desired /\ mismatch'=FALSE /\ wire'=wire+1 /\ expectedWire'=expectedWire+1
         /\ UNCHANGED <<gen,private,pending,queued,flight,desired,writes,expected>>
Leave == /\ entered /\ entered'=FALSE /\ pending'=0 /\ history'=EmptyHistory /\ mismatch'=FALSE
         /\ UNCHANGED <<gen,serial,private,queued,flight,desired,sent,writes,expected,wire,expectedWire>>
NewEditor == /\ entered /\ gen<2 /\ serial<MaxSerial-1
             /\ gen'=gen+1 /\ serial'=serial+2 /\ history'=[EmptyHistory EXCEPT ![serial+2]=gen+1]
             /\ \E p \in BOOLEAN: private'=p
             /\ pending'=0 /\ mismatch'=FALSE /\ sent'=desired /\ wire'=wire+2 /\ expectedWire'=expectedWire+2
             /\ UNCHANGED <<entered,queued,flight,desired,writes,expected>>
Callback == /\ entered /\ pending=0 /\ writes<2
            /\ \E p \in 1..3:
                 /\ pending'=p
                 /\ writes'=IF Mode=1 /\ p=1 THEN writes+1 ELSE writes
            /\ UNCHANGED <<gen,entered,serial,history,private,mismatch,queued,flight,desired,sent,expected,wire,expectedWire>>
Done == /\ entered /\ queued=0 /\ writes<2 /\ expected<2
        /\ \E d \in 0..serial:
           LET valid == history[d]=gen
               allowed == pending#3 \/ ~private
               accepted == valid /\ pending#0 /\ allowed
               faulty == (Mode=2 /\ ~valid /\ pending#0 /\ allowed) \/ (Mode=5 /\ valid /\ ~allowed)
           IN /\ writes'=IF accepted \/ faulty THEN writes+1 ELSE writes
              /\ expected'=IF accepted THEN expected+1 ELSE expected
              /\ queued'=IF valid THEN gen ELSE 0
              /\ mismatch'=(d#serial)
        /\ pending'=0
        /\ UNCHANGED <<gen,entered,serial,history,private,flight,desired,sent,wire,expectedWire>>
Pop == /\ queued#0 /\ ~flight /\ flight'=TRUE /\ queued'=0
       /\ UNCHANGED <<gen,entered,serial,history,private,pending,mismatch,desired,sent,writes,expected,wire,expectedWire>>
Receipt == /\ flight /\ flight'=FALSE
           /\ UNCHANGED <<gen,entered,serial,history,private,pending,mismatch,queued,desired,sent,writes,expected,wire,expectedWire>>
Projection == /\ desired<2 /\ desired'=desired+1
              /\ UNCHANGED <<gen,entered,serial,history,private,pending,mismatch,queued,flight,sent,writes,expected,wire,expectedWire>>
Sync == /\ entered /\ sent#desired /\ serial<MaxSerial
        /\ LET permit == ~mismatch /\ queued=0 /\ ~flight
               fault == (Mode=3 /\ mismatch) \/ (Mode=4 /\ (queued#0 \/ flight))
           IN /\ permit \/ fault
              /\ expectedWire'=IF permit THEN expectedWire+1 ELSE expectedWire
        /\ sent'=desired /\ serial'=serial+1 /\ history'=[history EXCEPT ![serial+1]=gen] /\ wire'=wire+1
        /\ UNCHANGED <<gen,entered,private,pending,mismatch,queued,flight,desired,writes,expected>>
Next == Enter \/ Leave \/ NewEditor \/ Callback \/ Done \/ Pop \/ Receipt \/ Projection \/ Sync \/ UNCHANGED vars
Spec == Init /\ [][Next]_vars
Correct == /\ writes=expected /\ wire=expectedWire
====
