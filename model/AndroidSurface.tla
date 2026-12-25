---- MODULE AndroidSurface ----
EXTENDS Naturals, FiniteSets
CONSTANT Mode
VARIABLES active,refActive,last,base,retired,closed,lease,busy,posted,admission,coverage,
          validEpoch,acks,refAcks,waiting,returned,steps
vars == <<active,refActive,last,base,retired,closed,lease,busy,posted,admission,coverage,
          validEpoch,acks,refAcks,waiting,returned,steps>>
Init == /\ active=0 /\ refActive=0 /\ last=0 /\ base={} /\ retired={} /\ closed=FALSE
        /\ lease=0 /\ busy=0 /\ posted=FALSE /\ admission=TRUE /\ coverage=TRUE
        /\ validEpoch=0 /\ acks=0 /\ refAcks=0 /\ waiting=0 /\ returned={} /\ steps=0
Attach == /\ steps<8
           /\ \E epoch \in 1..3:
              LET allowed == ~closed /\ epoch>last
                  bad == (Mode=1 /\ ~closed /\ epoch<=last) \/ (Mode=7 /\ closed /\ epoch>last)
                  apply == allowed \/ bad
              IN /\ active'=IF apply THEN epoch ELSE active
                 /\ refActive'=IF allowed THEN epoch ELSE refActive
                 /\ last'=IF allowed THEN epoch ELSE last
                 /\ base'=IF apply THEN base \cup {epoch} ELSE base
                 /\ retired'=IF apply /\ active>0 THEN retired \cup {active} ELSE retired
                 /\ steps'=steps+1
                 /\ UNCHANGED <<closed,lease,busy,posted,admission,coverage,validEpoch,acks,refAcks,waiting,returned>>
DropBase == /\ steps<8 /\ \E epoch \in base \cap retired:
               /\ base'=base\{epoch}
               /\ lease'=IF Mode=2 /\ lease=epoch THEN 0 ELSE lease
               /\ steps'=steps+1
               /\ UNCHANGED <<active,refActive,last,retired,closed,busy,posted,admission,coverage,validEpoch,acks,refAcks,waiting,returned>>
Lease == /\ steps<8 /\ busy=0
         /\ \E epoch \in base, full \in BOOLEAN:
            LET allowed == epoch=active /\ ~closed
                good == full \/ validEpoch=epoch
            IN /\ (allowed \/ (Mode=8 /\ ~allowed))
               /\ (good \/ Mode=6)
               /\ lease'=epoch /\ busy'=epoch /\ posted'=FALSE
               /\ admission'=allowed /\ coverage'=good /\ steps'=steps+1
               /\ UNCHANGED <<active,refActive,last,base,retired,closed,validEpoch,acks,refAcks,waiting,returned>>
Post == /\ steps<8 /\ busy>0 /\ ~posted
        /\ \E success \in BOOLEAN:
           LET accepted == success /\ busy=active
               bad == Mode=3 /\ success /\ busy#active
           IN /\ acks'=IF accepted \/ bad THEN acks+1 ELSE acks
              /\ refAcks'=IF accepted THEN refAcks+1 ELSE refAcks
              /\ validEpoch'=IF accepted \/ bad THEN busy ELSE 0
              /\ posted'=TRUE /\ steps'=steps+1
              /\ UNCHANGED <<active,refActive,last,base,retired,closed,lease,busy,admission,coverage,waiting,returned>>
Release == /\ steps<8 /\ busy>0
           /\ lease'=0 /\ busy'=0 /\ posted'=FALSE /\ admission'=TRUE /\ coverage'=TRUE /\ steps'=steps+1
           /\ UNCHANGED <<active,refActive,last,base,retired,closed,validEpoch,acks,refAcks,waiting,returned>>
Destroy == /\ steps<8 /\ waiting=0
           /\ \E epoch \in 1..last:
              LET matching == active=epoch
                  bad == Mode=5 /\ active>epoch
              IN /\ active'=IF matching \/ bad THEN 0 ELSE active
                 /\ refActive'=IF matching THEN 0 ELSE refActive
                 /\ retired'=IF matching \/ bad THEN retired \cup {active} ELSE retired
                 /\ waiting'=epoch /\ steps'=steps+1
                 /\ UNCHANGED <<last,base,closed,lease,busy,posted,admission,coverage,validEpoch,acks,refAcks,returned>>
DestroyReturn == /\ steps<8 /\ waiting>0
                 /\ ( (base \cap (1..waiting)={} /\ (busy=0 \/ busy>waiting)) \/ Mode=4)
                 /\ returned'=returned \cup (1..waiting) /\ waiting'=0 /\ steps'=steps+1
                 /\ UNCHANGED <<active,refActive,last,base,retired,closed,lease,busy,posted,admission,coverage,validEpoch,acks,refAcks>>
Close == /\ steps<8 /\ ~closed
         /\ closed'=TRUE /\ retired'=IF active>0 THEN retired \cup {active} ELSE retired
         /\ active'=0 /\ refActive'=0 /\ steps'=steps+1
         /\ UNCHANGED <<last,base,lease,busy,posted,admission,coverage,validEpoch,acks,refAcks,waiting,returned>>
Next == Attach \/ DropBase \/ Lease \/ Post \/ Release \/ Destroy \/ DestroyReturn \/ Close \/ (steps=8 /\ UNCHANGED vars)
Spec == Init /\ [][Next]_vars
Correct == /\ active=refActive /\ (~closed \/ active=0)
           /\ (active=0 \/ active \in base) /\ (busy=0 \/ (lease=busy /\ admission /\ coverage))
           /\ acks=refAcks /\ returned \cap base={} /\ (busy=0 \/ busy \notin returned)
====
