---- MODULE FramePacing ----
EXTENDS Naturals
CONSTANT Mode
VARIABLES tick, latest, shown, selected, captured, phase, queued, deadline,
          start, prevStart, starts, badWait
vars == <<tick,latest,shown,selected,captured,phase,queued,deadline,
          start,prevStart,starts,badWait>>
Init == /\ tick=0 /\ latest=0 /\ shown=0 /\ selected=0 /\ captured=0
        /\ phase="idle" /\ queued=FALSE /\ deadline=0
        /\ start=0 /\ prevStart=0 /\ starts=0 /\ badWait=FALSE
Publish == /\ latest<3 /\ latest'=latest+1
           /\ queued' \in BOOLEAN
           /\ UNCHANGED <<tick,shown,selected,captured,phase,deadline,
                          start,prevStart,starts,badWait>>
ConsumeWake == /\ queued /\ queued'=FALSE
               /\ UNCHANGED <<tick,latest,shown,selected,captured,phase,deadline,
                              start,prevStart,starts,badWait>>
Due == latest>shown /\ tick>=deadline
Wait == /\ phase="idle" /\ tick<7
        /\ (~Due \/ (Mode=4 /\ ~queued))
        /\ badWait'=Due /\ tick'=tick+1
        /\ UNCHANGED <<latest,shown,selected,captured,phase,queued,deadline,
                       start,prevStart,starts>>
Begin == /\ phase="idle" /\ starts<4
         /\ (latest>shown \/ Mode=3)
         /\ (tick>=deadline \/ Mode=2)
         /\ phase'="render" /\ captured'=latest
         /\ selected'=IF Mode=1 THEN shown ELSE latest
         /\ starts'=starts+1 /\ start'=tick /\ prevStart'=start
         /\ UNCHANGED <<tick,latest,shown,queued,deadline,badWait>>
RenderStep == /\ phase="render" /\ tick<7 /\ tick'=tick+1
              /\ UNCHANGED <<latest,shown,selected,captured,phase,queued,deadline,
                             start,prevStart,starts,badWait>>
Present == /\ phase="render" /\ phase'="idle" /\ shown'=selected
           /\ deadline'=IF tick>start+2 THEN tick ELSE start+2
           /\ UNCHANGED <<tick,latest,selected,captured,queued,start,prevStart,starts,badWait>>
Next == Publish \/ ConsumeWake \/ Wait \/ Begin \/ RenderStep \/ Present
        \/ (phase="idle" /\ tick=7 /\ UNCHANGED vars)
Spec == Init /\ [][Next]_vars
Safe == /\ shown<=latest
        /\ (phase="render" => selected=captured /\ selected>shown)
        /\ (starts>1 => start>=prevStart+2)
        /\ ~badWait
====
