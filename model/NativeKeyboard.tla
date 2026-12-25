---- MODULE NativeKeyboard ----
EXTENDS Naturals, Sequences
CONSTANT Mode
VARIABLES pending, high, output, expected, count, reset
vars == <<pending,high,output,expected,count,reset>>
Init == /\ pending=FALSE /\ high=FALSE /\ output = <<>> /\ expected = <<>> /\ count=0 /\ reset=FALSE
Active == count<5
Dead == /\ Active /\ pending'=TRUE /\ count'=count+1 /\ reset'=FALSE
        /\ output'=IF Mode=1 THEN Append(output,"dead") ELSE output
        /\ UNCHANGED <<high,expected>>
Plain == /\ Active /\ pending'=FALSE /\ count'=count+1 /\ reset'=FALSE
         /\ output'=Append(output,IF pending THEN "accent" ELSE "plain")
         /\ expected'=Append(expected,IF pending THEN "accent" ELSE "plain")
         /\ high'=FALSE
Reset == /\ Active /\ pending'=(Mode=2 /\ pending) /\ high'=(Mode=3 /\ high)
         /\ count'=count+1 /\ reset'=TRUE /\ UNCHANGED <<output,expected>>
High == /\ Active /\ high'=TRUE /\ count'=count+1 /\ reset'=FALSE
        /\ UNCHANGED <<pending,output,expected>>
Low == /\ Active /\ high'=FALSE /\ count'=count+1 /\ reset'=FALSE
       /\ output'=IF high \/ Mode=4 THEN Append(output,"scalar") ELSE output
       /\ expected'=IF high THEN Append(expected,"scalar") ELSE expected
       /\ UNCHANGED pending
Shortcut == /\ Active /\ pending'=FALSE /\ high'=FALSE /\ count'=count+1 /\ reset'=FALSE
            /\ output'=IF Mode=5 THEN Append(output,"shortcut") ELSE output
            /\ UNCHANGED expected
Next == Dead \/ Plain \/ Reset \/ High \/ Low \/ Shortcut \/ (~Active /\ UNCHANGED vars)
Spec == Init /\ [][Next]_vars
Correct == /\ output=expected /\ (reset => ~pending /\ ~high)
====
