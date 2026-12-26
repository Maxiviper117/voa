---- MODULE AndroidIMEHost ----
EXTENDS Naturals
CONSTANT Fault
VARIABLES token, active, shown, blocked, public, queued, sent, bad, steps
vars == <<token,active,shown,blocked,public,queued,sent,bad,steps>>
Init == /\ token=1 /\ active=FALSE /\ shown=FALSE /\ blocked=FALSE
        /\ public=FALSE /\ queued=0 /\ sent=0 /\ bad=FALSE /\ steps=0
Attach == /\ steps<9 /\ token'=token+1 /\ active'=FALSE /\ shown'=FALSE
          /\ queued'=(IF Fault=2 THEN queued ELSE 0) /\ sent'=0 /\ public'=FALSE
          /\ steps'=steps+1 /\ UNCHANGED <<blocked,bad>>
Post == /\ steps<9 /\ ~shown /\ shown'=TRUE /\ steps'=steps+1
        /\ UNCHANGED <<token,active,blocked,public,queued,sent,bad>>
Focus == /\ steps<9 /\ shown /\ (~blocked \/ Fault=3)
         /\ token'=token+1 /\ active'=TRUE /\ queued'=0 /\ sent'=0
         /\ public'\in BOOLEAN /\ bad'=(bad \/ blocked)
         /\ steps'=steps+1 /\ UNCHANGED <<shown,blocked>>
Lose == /\ steps<9 /\ active /\ blocked'=TRUE /\ active'=FALSE /\ token'=token+1
        /\ public'=FALSE /\ queued'=0 /\ sent'=0 /\ steps'=steps+1
        /\ UNCHANGED <<shown,bad>>
Empty == /\ steps<9 /\ shown /\ blocked /\ blocked'=FALSE /\ steps'=steps+1
         /\ UNCHANGED <<token,active,shown,public,queued,sent,bad>>
(* Same-SurfaceHolder keyboard resize is exposure: token and shadow survive. *)
Expose == /\ steps<9 /\ shown /\ shown'=FALSE /\ steps'=steps+1
          /\ token'=(IF Fault=6 /\ active THEN token+1 ELSE token)
          /\ bad'=(bad \/ (active /\ token'#token))
          /\ UNCHANGED <<active,blocked,public,queued,sent>>
Edit == /\ steps<9 /\ active /\ public /\ queued=0 /\ sent=0
        /\ \E nativeToken \in 1..token:
           /\ (nativeToken=token \/ Fault=1)
           /\ queued'=nativeToken /\ bad'=(bad \/ nativeToken#token)
        /\ steps'=steps+1 /\ UNCHANGED <<token,active,shown,blocked,public,sent>>
Dequeue == /\ steps<9 /\ shown /\ active /\ queued#0 /\ sent=0
           /\ sent'=queued /\ queued'=0 /\ steps'=steps+1
           /\ bad'=(bad \/ queued#token) /\ UNCHANGED <<token,active,shown,blocked,public>>
Ack == /\ steps<9 /\ sent#0 /\ sent'=0 /\ steps'=steps+1
       /\ UNCHANGED <<token,active,shown,blocked,public,queued,bad>>
Barrier == /\ steps<9 /\ (sent#0 \/ (Fault=4 /\ queued#0))
           /\ token'=token+1 /\ queued'=0 /\ sent'=0
           /\ bad'=(bad \/ sent=0) /\ steps'=steps+1
           /\ UNCHANGED <<active,shown,blocked,public>>
Query == /\ steps<9 /\ active /\ (public \/ Fault=5)
         /\ bad'=(bad \/ ~public) /\ steps'=steps+1
         /\ UNCHANGED <<token,active,shown,blocked,public,queued,sent>>
Wait == /\ steps<9 /\ steps'=steps+1
        /\ UNCHANGED <<token,active,shown,blocked,public,queued,sent,bad>>
Next == Attach \/ Post \/ Focus \/ Lose \/ Empty \/ Expose \/ Edit \/ Dequeue \/ Ack \/ Barrier \/ Query \/ Wait \/ (steps=9 /\ UNCHANGED vars)
Spec == Init /\ [][Next]_vars
Correct == /\ ~bad /\ (queued=0 \/ (queued=token /\ active))
           /\ (sent=0 \/ (sent=token /\ active)) /\ (blocked => ~active)
====
