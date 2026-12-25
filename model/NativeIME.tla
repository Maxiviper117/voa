---- MODULE NativeIME ----
EXTENDS Naturals, FiniteSets
CONSTANT Mode
VARIABLES epoch, focus, composing, captured, delivered, serial, accepted, model, step, bad
vars == <<epoch,focus,composing,captured,delivered,serial,accepted,model,step,bad>>
Init == /\ epoch=1 /\ focus=TRUE /\ composing=FALSE /\ captured=0
        /\ delivered=FALSE /\ serial=0 /\ accepted=0 /\ model=0 /\ step=0 /\ bad=FALSE
Running == step<8
Start == /\ Running /\ focus /\ ~composing /\ ~delivered
         /\ composing'=TRUE /\ captured'=epoch
         /\ step'=step+1 /\ UNCHANGED <<epoch,focus,delivered,serial,accepted,model,bad>>
Preedit == /\ Running /\ composing
           /\ model'=(IF Mode=1 THEN model+1 ELSE model)
           /\ bad'=(bad \/ Mode=1)
           /\ step'=step+1 /\ UNCHANGED <<epoch,focus,composing,captured,delivered,serial,accepted>>
Change == /\ Running /\ epoch'=epoch+1 /\ focus'\in BOOLEAN
          /\ composing'=FALSE /\ step'=step+1
          /\ UNCHANGED <<captured,delivered,serial,accepted,model,bad>>
Cancel == /\ Running /\ composing /\ composing'=FALSE
          /\ step'=step+1 /\ UNCHANGED <<epoch,focus,captured,delivered,serial,accepted,model,bad>>
Result == /\ Running /\ (composing \/ Mode=2) /\ ~delivered
          /\ serial'=serial+1 /\ delivered'=TRUE /\ composing'=FALSE
          /\ bad'=(bad \/ ~composing)
          /\ step'=step+1 /\ UNCHANGED <<epoch,focus,captured,accepted,model>>
Accept == /\ Running /\ delivered /\ focus
          /\ (captured=epoch \/ Mode=3) /\ (serial>accepted \/ Mode=4)
          /\ accepted'=serial /\ model'=model+1
          /\ delivered'=(IF Mode=4 THEN delivered ELSE FALSE)
          /\ bad'=(bad \/ captured#epoch \/ serial<=accepted)
          /\ step'=step+1 /\ UNCHANGED <<epoch,focus,composing,captured,serial>>
Reject == /\ Running /\ delivered /\ delivered'=FALSE
          /\ step'=step+1 /\ UNCHANGED <<epoch,focus,composing,captured,serial,accepted,model,bad>>
Next == Start \/ Preedit \/ Change \/ Cancel \/ Result \/ Accept \/ Reject \/ (~Running /\ UNCHANGED vars)
Spec == Init /\ [][Next]_vars
Correct == ~bad /\ model<=serial
====
