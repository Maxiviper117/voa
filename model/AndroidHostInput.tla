---- MODULE AndroidHostInput ----
EXTENDS Naturals, Sequences
CONSTANT Fault
VARIABLES epoch, active, ticket, shownEpoch, shownTicket, pendingEpoch, pendingTicket,
          contact, queue, expectedEpoch, expectedTicket, bad, steps
vars == <<epoch,active,ticket,shownEpoch,shownTicket,pendingEpoch,pendingTicket,
          contact,queue,expectedEpoch,expectedTicket,bad,steps>>
Init == /\ epoch=0 /\ active=FALSE /\ ticket=0 /\ shownEpoch=0 /\ shownTicket=0
        /\ pendingEpoch=0 /\ pendingTicket=0 /\ contact=0 /\ queue= << >>
        /\ expectedEpoch=0 /\ expectedTicket=0 /\ bad=FALSE /\ steps=0
Ready == active /\ shownEpoch=epoch /\ shownTicket=ticket
Attach == /\ steps<9 /\ epoch<3 /\ epoch'=epoch+1 /\ active'=TRUE /\ ticket'=ticket+1
          /\ contact'=IF Fault=3 THEN contact ELSE 0
          /\ queue'=IF Fault=3 THEN queue ELSE << >>
          /\ steps'=steps+1
          /\ UNCHANGED <<shownEpoch,shownTicket,pendingEpoch,pendingTicket,expectedEpoch,expectedTicket,bad>>
Detach == /\ steps<9 /\ active /\ active'=FALSE /\ ticket'=ticket+1
          /\ contact'=0 /\ queue'= << >> /\ steps'=steps+1
          /\ UNCHANGED <<epoch,shownEpoch,shownTicket,pendingEpoch,pendingTicket,expectedEpoch,expectedTicket,bad>>
Expose == /\ steps<9 /\ active /\ ticket'=ticket+1 /\ steps'=steps+1
          /\ UNCHANGED <<epoch,active,shownEpoch,shownTicket,pendingEpoch,pendingTicket,contact,queue,expectedEpoch,expectedTicket,bad>>
Begin == /\ steps<9 /\ active /\ pendingEpoch=0
         /\ pendingEpoch'=epoch /\ pendingTicket'=ticket /\ steps'=steps+1
         /\ UNCHANGED <<epoch,active,ticket,shownEpoch,shownTicket,contact,queue,expectedEpoch,expectedTicket,bad>>
Finish == /\ steps<9 /\ pendingEpoch>0
          /\ \E success \in BOOLEAN:
             LET ok == active /\ pendingEpoch=epoch /\ success
                 accept == ok \/ (success /\ Fault=1)
             IN /\ shownEpoch'=IF accept THEN pendingEpoch ELSE shownEpoch
                /\ shownTicket'=IF accept THEN (IF Fault=2 THEN ticket ELSE pendingTicket) ELSE shownTicket
                /\ expectedEpoch'=IF ok THEN pendingEpoch ELSE expectedEpoch
                /\ expectedTicket'=IF ok THEN pendingTicket ELSE expectedTicket
          /\ pendingEpoch'=0 /\ pendingTicket'=0 /\ steps'=steps+1
          /\ UNCHANGED <<epoch,active,ticket,contact,queue,bad>>
Down == /\ steps<9 /\ active /\ contact=0 /\ Len(queue)<2 /\ (Ready \/ Fault=4)
        /\ contact'=epoch /\ queue'=Append(queue,epoch) /\ bad'=(bad \/ ~Ready)
        /\ steps'=steps+1
        /\ UNCHANGED <<epoch,active,ticket,shownEpoch,shownTicket,pendingEpoch,pendingTicket,expectedEpoch,expectedTicket>>
Up == /\ steps<9 /\ Ready /\ Len(queue)<2 /\ (contact=epoch \/ Fault=5)
      /\ bad'=(bad \/ contact#epoch) /\ contact'=0 /\ queue'=Append(queue,epoch)
      /\ steps'=steps+1
      /\ UNCHANGED <<epoch,active,ticket,shownEpoch,shownTicket,pendingEpoch,pendingTicket,expectedEpoch,expectedTicket>>
Cancel == /\ steps<9 /\ contact#0
          /\ contact'=0 /\ queue'= << >> /\ steps'=steps+1
          /\ UNCHANGED <<epoch,active,ticket,shownEpoch,shownTicket,pendingEpoch,pendingTicket,expectedEpoch,expectedTicket,bad>>
Poll == /\ steps<9 /\ Ready /\ Len(queue)>0 /\ queue'=Tail(queue)
        /\ bad'=(bad \/ Head(queue)#epoch) /\ steps'=steps+1
        /\ UNCHANGED <<epoch,active,ticket,shownEpoch,shownTicket,pendingEpoch,pendingTicket,contact,expectedEpoch,expectedTicket>>
Wait == /\ steps<9 /\ steps'=steps+1
        /\ UNCHANGED <<epoch,active,ticket,shownEpoch,shownTicket,pendingEpoch,pendingTicket,contact,queue,expectedEpoch,expectedTicket,bad>>
Next == Attach \/ Detach \/ Expose \/ Begin \/ Finish \/ Down \/ Up \/ Cancel \/ Poll \/ Wait \/ (steps=9 /\ UNCHANGED vars)
Spec == Init /\ [][Next]_vars
Correct == /\ shownEpoch=expectedEpoch /\ shownTicket=expectedTicket /\ ~bad
           /\ (contact=0 \/ (active /\ contact=epoch))
           /\ \A i \in 1..Len(queue): queue[i]=epoch /\ active
====
