---- MODULE WaylandDrop ----
EXTENDS Naturals, FiniteSets
CONSTANT Mode
VARIABLES phase, zone, target, copy, dropped, bytes, serial, receipt, admitted, finished, proof
vars == <<phase,zone,target,copy,dropped,bytes,serial,receipt,admitted,finished,proof>>
Init == /\ phase=0 /\ zone=1 /\ target=0 /\ copy=FALSE /\ dropped=FALSE /\ bytes=0
        /\ serial=0 /\ receipt=0 /\ admitted=FALSE /\ finished=FALSE /\ proof=FALSE
Enter == /\ phase=0 /\ serial<2 /\ \E c \in BOOLEAN: copy'=c
         /\ phase'=1 /\ target'=zone /\ dropped'=FALSE /\ bytes'=0 /\ receipt'=0
         /\ admitted'=FALSE /\ finished'=FALSE /\ proof'=FALSE /\ UNCHANGED <<zone,serial>>
Retire == /\ zone'=3-zone /\ UNCHANGED <<phase,target,copy,dropped,bytes,serial,receipt,admitted,finished,proof>>
Drop == /\ phase=1 /\ zone=target /\ copy /\ phase'=2 /\ dropped'=TRUE
        /\ UNCHANGED <<zone,target,copy,bytes,serial,receipt,admitted,finished,proof>>
Chunk == /\ (phase=2 \/ (Mode=1 /\ phase=1)) /\ bytes<3 /\ bytes'=bytes+1
         /\ IF bytes'=3 THEN phase'=0 ELSE UNCHANGED phase
         /\ UNCHANGED <<zone,target,copy,dropped,serial,receipt,admitted,finished,proof>>
EOFDrop == /\ phase=2 /\ bytes>0 /\ bytes<=2
           /\ IF zone=target \/ Mode=4 THEN
                 /\ phase'=3 /\ serial'=serial+1 /\ proof'=(zone=target)
                 /\ finished'=(Mode=2)
               ELSE /\ phase'=0 /\ UNCHANGED <<serial,proof,finished>>
           /\ UNCHANGED <<zone,target,copy,dropped,bytes,receipt,admitted>>
Ack == /\ phase=3 /\ \E id \in 1..2, ok \in BOOLEAN:
         /\ IF id=serial \/ Mode=3 THEN
               /\ receipt'=id /\ admitted'=ok /\ finished'=ok /\ phase'=0
             ELSE UNCHANGED <<receipt,admitted,finished,phase>>
         /\ UNCHANGED <<zone,target,copy,dropped,bytes,serial,proof>>
Leave == /\ phase=1 /\ phase'=0
         /\ UNCHANGED <<zone,target,copy,dropped,bytes,serial,receipt,admitted,finished,proof>>
Timeout == /\ phase#0 /\ phase'=0 /\ finished'=FALSE
           /\ UNCHANGED <<zone,target,copy,dropped,bytes,serial,receipt,admitted,proof>>
Next == Enter \/ Retire \/ Drop \/ Chunk \/ EOFDrop \/ Ack \/ Leave \/ Timeout
Spec == Init /\ [][Next]_vars
Correct == /\ (bytes>0 => dropped)
           /\ (phase=3 => dropped /\ copy /\ proof /\ bytes<=2)
           /\ (finished => receipt=serial /\ admitted /\ proof /\ serial>0)
====
