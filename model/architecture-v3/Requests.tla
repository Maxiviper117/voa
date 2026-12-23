---- MODULE Requests ----
EXTENDS Naturals, Sequences, FiniteSets
CONSTANT Mode
VARIABLES live, epoch, gen, query, loading, result, reqs, pending, mailbox, duplicated, bad
vars == <<live,epoch,gen,query,loading,result,reqs,pending,mailbox,duplicated,bad>>
Empty == <<0,0,0>>
Init ==
 /\ live = TRUE
 /\ epoch = 1
 /\ gen = 0
 /\ query = 0
 /\ loading = FALSE
 /\ result = Empty
 /\ reqs = <<>>
 /\ pending = {}
 /\ mailbox = <<>>
 /\ duplicated = {}
 /\ bad = FALSE
Issue(q) ==
 /\ live
 /\ Len(reqs) < 3
 /\ gen' = gen+1
 /\ query' = q
 /\ loading' = TRUE
 /\ result' = Empty
 /\ reqs' = Append(reqs,<<epoch,gen+1,q>>)
 /\ pending' = pending \cup {Len(reqs)+1}
 /\ UNCHANGED <<live,epoch,mailbox,duplicated,bad>>
Complete(i) ==
 /\ i \in pending
 /\ pending' = pending \ {i}
 /\ mailbox' = Append(mailbox,i)
 /\ UNCHANGED <<live,epoch,gen,query,loading,result,reqs,duplicated,bad>>
Duplicate(i) ==
 /\ i \in 1..Len(reqs)
 /\ i \notin pending
 /\ i \notin duplicated
 /\ duplicated' = duplicated \cup {i}
 /\ mailbox' = Append(mailbox,i)
 /\ UNCHANGED <<live,epoch,gen,query,loading,result,reqs,pending,bad>>
Receive ==
 /\ Len(mailbox) > 0
 /\ LET r == reqs[Head(mailbox)]
        correct == live /\ loading /\ r[1] = epoch /\ r[2] = gen
        accept == CASE Mode = 1 -> live /\ loading /\ r[3] = query
                    [] Mode = 2 -> live /\ loading /\ r[2] = gen
                    [] Mode = 3 -> live /\ r[1] = epoch /\ r[2] = gen
                    [] Mode = 4 -> loading /\ r[1] = epoch /\ r[2] = gen
                    [] Mode = 5 -> FALSE
                    [] OTHER -> correct
    IN /\ bad' = (bad \/ (accept /\ ~correct))
       /\ loading' = IF accept THEN FALSE ELSE loading
       /\ result' = IF accept THEN r ELSE result
 /\ mailbox' = Tail(mailbox)
 /\ UNCHANGED <<live,epoch,gen,query,reqs,pending,duplicated>>
Dispose ==
 /\ live
 /\ live' = FALSE
 /\ loading' = IF Mode = 4 THEN loading ELSE FALSE
 /\ result' = Empty
 /\ UNCHANGED <<epoch,gen,query,reqs,pending,mailbox,duplicated,bad>>
Mount ==
 /\ ~live
 /\ epoch < 2
 /\ live' = TRUE
 /\ epoch' = epoch+1
 /\ gen' = 0
 /\ query' = 0
 /\ loading' = FALSE
 /\ result' = Empty
 /\ UNCHANGED <<reqs,pending,mailbox,duplicated,bad>>
Next == (\E q \in 0..1: Issue(q)) \/ (\E i \in 1..Len(reqs): Complete(i) \/ Duplicate(i)) \/ Receive \/ Dispose \/ Mount
Spec == Init /\ [][Next]_vars
Fresh == ~bad
ResultCurrent == result = Empty \/ (live /\ ~loading /\ result = <<epoch,gen,query>>)
CurrentSettles == (live /\ gen > 0 /\ Len(mailbox) = 0 /\
  (\E i \in 1..Len(reqs): reqs[i] = <<epoch,gen,query>> /\ i \notin pending)) => ~loading
====
