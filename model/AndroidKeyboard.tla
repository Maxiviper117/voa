---- MODULE AndroidKeyboard ----
EXTENDS Naturals, Sequences
CONSTANT Fault
VARIABLES queue, epoch, generation, ready, focused, nextID, lastID, bad, steps
vars == <<queue,epoch,generation,ready,focused,nextID,lastID,bad,steps>>
Init == /\ queue= << >> /\ epoch=1 /\ generation=1 /\ ready=FALSE
        /\ focused=TRUE /\ nextID=0 /\ lastID=0 /\ bad=FALSE /\ steps=0
Admit == /\ steps<8 /\ Len(queue)<2
         /\ \E kind \in 1..3, ep \in 1..epoch, gen \in 0..generation:
              /\ (ready \/ Fault=1)
              /\ (ep=epoch \/ Fault=2)
              /\ (gen=0 \/ (focused /\ gen=generation) \/ Fault=3)
              /\ queue'=Append(queue,<<nextID+1,ep,gen,kind>>)
              /\ bad'=(bad \/ ~ready \/ ep#epoch \/ (gen#0 /\ (~focused \/ gen#generation)))
         /\ nextID'=nextID+1 /\ steps'=steps+1
         /\ UNCHANGED <<epoch,generation,ready,focused,lastID>>
Post == /\ steps<8 /\ ~ready /\ ready'=TRUE /\ steps'=steps+1
        /\ UNCHANGED <<queue,epoch,generation,focused,nextID,lastID,bad>>
Resize == /\ steps<8 /\ ready /\ epoch'=epoch+1 /\ ready'=FALSE
          /\ queue'=(IF Fault=4 THEN queue ELSE << >>) /\ steps'=steps+1
          /\ UNCHANGED <<generation,focused,nextID,lastID,bad>>
Focus == /\ steps<8 /\ ready /\ generation'=generation+1 /\ focused'=~focused
         /\ steps'=steps+1 /\ UNCHANGED <<queue,epoch,ready,nextID,lastID,bad>>
Poll == /\ steps<8 /\ ready /\ Len(queue)>0
        /\ LET i == IF Fault=5 THEN Len(queue) ELSE 1
               q == queue[i]
               valid == q[2]=epoch /\ (q[3]=0 \/ (focused /\ q[3]=generation))
           IN /\ queue'=(IF Fault=6 THEN queue ELSE IF i=1 THEN Tail(queue) ELSE SubSeq(queue,1,i-1))
              /\ lastID'=(IF valid \/ Fault=7 THEN q[1] ELSE lastID)
              /\ bad'=(bad \/ (valid /\ q[1]<=lastID) \/ (i#1) \/ (Fault=7 /\ ~valid))
        /\ steps'=steps+1
        /\ UNCHANGED <<epoch,generation,ready,focused,nextID>>
CancelTouch == /\ steps<8 /\ ready /\ Len(queue)>0
               /\ \E i \in 1..Len(queue): queue[i][4]=1
               /\ LET kept == SelectSeq(queue,LAMBDA q: q[4]#1)
                  IN /\ queue'=(IF Fault=8 THEN << >> ELSE kept)
                     /\ bad'=(bad \/ (Fault=8 /\ Len(kept)>0))
               /\ steps'=steps+1 /\ UNCHANGED <<epoch,generation,ready,focused,nextID,lastID>>
Wait == /\ steps<8 /\ steps'=steps+1 /\ UNCHANGED <<queue,epoch,generation,ready,focused,nextID,lastID,bad>>
Next == Admit \/ Post \/ Resize \/ Focus \/ Poll \/ CancelTouch \/ Wait \/ (steps=8 /\ UNCHANGED vars)
Spec == Init /\ [][Next]_vars
Correct == /\ ~bad /\ \A i \in 1..Len(queue): queue[i][2]=epoch
====
