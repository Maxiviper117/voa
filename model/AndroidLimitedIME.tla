---- MODULE AndroidLimitedIME ----
EXTENDS Naturals, Sequences
CONSTANT Fault
VARIABLES mode, token, depth, draft, pending, sent, serial, receipt, nextID, lastID, bad, steps
vars == <<mode,token,depth,draft,pending,sent,serial,receipt,nextID,lastID,bad,steps>>
Init == /\ mode=1 /\ token=1 /\ depth=0 /\ draft=FALSE /\ pending= << >>
        /\ sent=0 /\ serial=0 /\ receipt=0 /\ nextID=0 /\ lastID=0 /\ bad=FALSE /\ steps=0
Limited == mode=1 \/ mode=2
Begin == /\ steps<9 /\ Limited /\ depth<2 /\ Len(pending)<2
         /\ depth'=depth+1 /\ steps'=steps+1 /\ UNCHANGED <<mode,token,draft,pending,sent,serial,receipt,nextID,lastID,bad>>
Edit == /\ steps<9 /\ Limited /\ Len(pending)<2
        /\ \E t \in 1..token, range \in BOOLEAN:
              /\ (t=token \/ Fault=1) /\ (~range \/ Fault=2)
              /\ bad'=(bad \/ t#token \/ range)
        /\ pending'=(IF depth=0 THEN Append(pending,nextID+1) ELSE pending)
        /\ nextID'=(IF depth=0 THEN nextID+1 ELSE nextID)
        /\ draft'=(depth#0) /\ steps'=steps+1
        /\ UNCHANGED <<mode,token,depth,sent,serial,receipt,lastID>>
End == /\ steps<9 /\ Limited /\ depth>0
       /\ depth'=depth-1
       /\ LET flush == draft /\ (depth=1 \/ Fault=3)
          IN /\ pending'=(IF flush THEN Append(pending,nextID+1) ELSE pending)
             /\ nextID'=(IF flush THEN nextID+1 ELSE nextID)
             /\ draft'=(draft /\ ~flush) /\ bad'=(bad \/ (flush /\ depth#1))
       /\ steps'=steps+1 /\ UNCHANGED <<mode,token,sent,serial,receipt,lastID>>
Send == /\ steps<9 /\ Limited /\ Len(pending)>0 /\ (sent=0 \/ Fault=4)
        /\ sent'=Head(pending) /\ pending'=Tail(pending) /\ serial'=serial+1
        /\ bad'=(bad \/ sent#0 \/ Head(pending)<=lastID)
        /\ lastID'=Head(pending) /\ steps'=steps+1
        /\ UNCHANGED <<mode,token,depth,draft,receipt,nextID>>
Ack == /\ steps<9 /\ sent#0
       /\ \E r \in 0..serial: /\ (r=serial \/ Fault=5) /\ receipt'=r /\ bad'=(bad \/ r#serial)
       /\ sent'=0 /\ steps'=steps+1 /\ UNCHANGED <<mode,token,depth,draft,pending,serial,nextID,lastID>>
Reset == /\ steps<9 /\ sent#0 /\ token'=token+1 /\ sent'=0 /\ depth'=0 /\ draft'=FALSE
         /\ pending'=(IF Fault=6 THEN pending ELSE << >>)
         /\ bad'=(bad \/ (Fault=6 /\ Len(pending)>0))
         /\ steps'=steps+1 /\ UNCHANGED <<mode,serial,receipt,nextID,lastID>>
ModeChange == /\ steps<9 /\ \E m \in 0..3: m#mode /\ mode'=m
              /\ token'=(IF Fault=7 THEN token ELSE token+1) /\ depth'=0 /\ draft'=FALSE /\ pending'= << >> /\ sent'=0
              /\ bad'=(bad \/ token'=token) /\ steps'=steps+1 /\ UNCHANGED <<serial,receipt,nextID,lastID>>
Query == /\ steps<9 /\ (mode=3 \/ Fault=8) /\ bad'=(bad \/ mode#3)
         /\ steps'=steps+1 /\ UNCHANGED <<mode,token,depth,draft,pending,sent,serial,receipt,nextID,lastID>>
Wait == /\ steps<9 /\ steps'=steps+1 /\ UNCHANGED <<mode,token,depth,draft,pending,sent,serial,receipt,nextID,lastID,bad>>
Next == Begin \/ Edit \/ End \/ Send \/ Ack \/ Reset \/ ModeChange \/ Query \/ Wait \/ (steps=9 /\ UNCHANGED vars)
Spec == Init /\ [][Next]_vars
Correct == /\ ~bad /\ Len(pending)<=2
           /\ (mode=0 \/ mode=3 => sent=0 /\ Len(pending)=0 /\ depth=0)
====
