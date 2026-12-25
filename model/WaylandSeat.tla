---- MODULE WaylandSeat ----
EXTENDS Naturals, FiniteSets
CONSTANT Mode
Contacts == 1..2
VARIABLES held, primary, focus, keyDown, repeatOn, scheduled, badUp, stolen, wheelOut, wheelExpected, cancelled
vars == <<held,primary,focus,keyDown,repeatOn,scheduled,badUp,stolen,wheelOut,wheelExpected,cancelled>>
Init == /\ held={} /\ primary=0 /\ focus=TRUE /\ keyDown=FALSE /\ repeatOn=TRUE /\ scheduled=FALSE
        /\ badUp=FALSE /\ stolen=FALSE /\ wheelOut=0 /\ wheelExpected=0 /\ cancelled=FALSE
Down == /\ \E c \in Contacts \ held:
           /\ held'=held\cup{c}
           /\ primary'=(IF primary=0 \/ Mode=3 THEN c ELSE primary)
           /\ stolen'=(primary#0 /\ primary'#primary) /\ cancelled'=FALSE
           /\ UNCHANGED <<focus,keyDown,repeatOn,scheduled,badUp,wheelOut,wheelExpected>>
Up == /\ \E c \in Contacts:
         /\ (c\in held \/ Mode=1)
         /\ badUp'=(c \notin held) /\ held'=held \ {c}
         /\ primary'=(IF primary=c THEN 0 ELSE primary)
         /\ UNCHANGED <<focus,keyDown,repeatOn,scheduled,stolen,wheelOut,wheelExpected,cancelled>>
LoseFocus == /\ focus /\ focus'=FALSE /\ held'={} /\ primary'=0
             /\ keyDown'=FALSE /\ scheduled'=(IF Mode=2 THEN scheduled ELSE FALSE) /\ cancelled'=TRUE
             /\ UNCHANGED <<repeatOn,badUp,stolen,wheelOut,wheelExpected>>
GainFocus == /\ ~focus /\ focus'=TRUE
             /\ UNCHANGED <<held,primary,keyDown,repeatOn,scheduled,badUp,stolen,wheelOut,wheelExpected,cancelled>>
Press == /\ focus /\ ~keyDown /\ keyDown'=TRUE /\ scheduled'=repeatOn
         /\ UNCHANGED <<held,primary,focus,repeatOn,badUp,stolen,wheelOut,wheelExpected,cancelled>>
Release == /\ keyDown /\ keyDown'=FALSE /\ scheduled'=FALSE
           /\ UNCHANGED <<held,primary,focus,repeatOn,badUp,stolen,wheelOut,wheelExpected,cancelled>>
ToggleRepeat == /\ repeatOn'=~repeatOn /\ scheduled'=(IF repeatOn' THEN scheduled ELSE FALSE)
                /\ UNCHANGED <<held,primary,focus,keyDown,badUp,stolen,wheelOut,wheelExpected,cancelled>>
WheelFrame == /\ \E raw, discrete, high \in 0..1:
                  /\ wheelExpected'=(IF high#0 THEN high*12 ELSE IF discrete#0 THEN discrete*48 ELSE raw)
                  /\ wheelOut'=(IF Mode=4 THEN raw+discrete*48+high*12 ELSE wheelExpected')
               /\ UNCHANGED <<held,primary,focus,keyDown,repeatOn,scheduled,badUp,stolen,cancelled>>
CancelContacts == /\ held#{} /\ cancelled'=TRUE
                  /\ held'=(IF Mode=5 THEN held ELSE {}) /\ primary'=0
                  /\ UNCHANGED <<focus,keyDown,repeatOn,scheduled,badUp,stolen,wheelOut,wheelExpected>>
Next == CancelContacts \/ Down \/ Up \/ LoseFocus \/ GainFocus \/ Press \/ Release \/ ToggleRepeat \/ WheelFrame
Spec == Init /\ [][Next]_vars
Correct == /\ (primary=0 \/ primary\in held)
           /\ ~badUp /\ ~stolen
           /\ (scheduled => focus /\ keyDown /\ repeatOn)
           /\ wheelOut=wheelExpected /\ (cancelled => held={} /\ primary=0)
====
