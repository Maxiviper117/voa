---- MODULE WaylandClipboard ----
EXTENDS Naturals, FiniteSets
CONSTANT Mode
VARIABLES focus, serial, nextID, pending, kind, received, done, success, proof, bytes, usedSerial, issuedSerial
vars == <<focus,serial,nextID,pending,kind,received,done,success,proof,bytes,usedSerial,issuedSerial>>
Init == /\ focus=TRUE /\ serial=0 /\ nextID=0 /\ pending=0 /\ kind=0 /\ received=0
        /\ done=0 /\ success=FALSE /\ proof=FALSE /\ bytes=0 /\ usedSerial=0 /\ issuedSerial=0
Gesture == /\ focus /\ issuedSerial<2 /\ issuedSerial'=issuedSerial+1 /\ serial'=issuedSerial'
           /\ UNCHANGED <<focus,nextID,pending,kind,received,done,success,proof,bytes,usedSerial>>
Write == /\ focus /\ pending=0 /\ serial>0 /\ nextID<3
         /\ nextID'=nextID+1 /\ pending'=nextID' /\ kind'=1 /\ bytes'=0
         /\ usedSerial'=serial /\ serial'=(IF Mode=2 THEN serial ELSE 0)
         /\ success'=FALSE /\ proof'=FALSE /\ received'=0
         /\ UNCHANGED <<focus,done,issuedSerial>>
Read == /\ focus /\ pending=0 /\ nextID<3
        /\ nextID'=nextID+1 /\ pending'=nextID' /\ kind'=2 /\ bytes'=0
        /\ success'=FALSE /\ proof'=FALSE /\ received'=0
        /\ UNCHANGED <<focus,serial,done,usedSerial,issuedSerial>>
Confirm == /\ pending>0 /\ kind=1 /\ focus
           /\ \E marker \in 1..3:
               /\ received'=marker
               /\ IF marker=pending \/ Mode=1 THEN
                     /\ done'=pending /\ pending'=0 /\ success'=TRUE /\ proof'=(marker=pending)
                   ELSE UNCHANGED <<done,pending,success,proof>>
           /\ UNCHANGED <<focus,serial,nextID,kind,bytes,usedSerial,issuedSerial>>
Chunk == /\ pending>0 /\ kind=2 /\ bytes<3
         /\ bytes'=bytes+1
         /\ IF bytes'=3 /\ Mode#4 THEN
               /\ done'=pending /\ pending'=0 /\ success'=FALSE /\ proof'=FALSE
             ELSE UNCHANGED <<done,pending,success,proof>>
         /\ UNCHANGED <<focus,serial,nextID,kind,received,usedSerial,issuedSerial>>
EOFRead == /\ pending>0 /\ kind=2
           /\ done'=pending /\ pending'=0 /\ success'=TRUE /\ proof'=(bytes<=2)
           /\ UNCHANGED <<focus,serial,nextID,kind,received,bytes,usedSerial,issuedSerial>>
Timeout == /\ pending>0 /\ done'=pending /\ pending'=0 /\ success'=FALSE /\ proof'=FALSE
           /\ UNCHANGED <<focus,serial,nextID,kind,received,bytes,usedSerial,issuedSerial>>
Blur == /\ focus /\ focus'=FALSE /\ serial'=0
        /\ IF pending>0 THEN
              /\ done'=pending /\ pending'=0 /\ success'=(Mode=3) /\ proof'=FALSE
            ELSE UNCHANGED <<done,pending,success,proof>>
        /\ UNCHANGED <<nextID,kind,received,bytes,usedSerial,issuedSerial>>
Focus == /\ ~focus /\ focus'=TRUE
         /\ UNCHANGED <<serial,nextID,pending,kind,received,done,success,proof,bytes,usedSerial,issuedSerial>>
Next == Gesture \/ Write \/ Read \/ Confirm \/ Chunk \/ EOFRead \/ Timeout \/ Blur \/ Focus
Spec == Init /\ [][Next]_vars
Correct == /\ (success => proof /\ done>0)
           /\ (serial>0 => serial>usedSerial)
           /\ (pending>0 => focus /\ pending>done)
====
