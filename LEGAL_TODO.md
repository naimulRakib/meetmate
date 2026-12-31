# Open legal questions

The community rules, privacy policy and terms (`web/src/legal.ts`) are drafts
written to match the code. No lawyer has seen them. Settle these before anyone
outside testing uses the app.

## Missing from the drafts
1. The app now shows `OPERATOR_NAME` and `CONTACT_EMAIL`. Is a name and an
   email enough, or are a postal address and registration needed?
2. How does someone ask a privacy question, complain, or ask to see or correct
   their data? There is no route except the delete button and one appeal per ban.
3. Which law and courts apply, and which language version wins if Bangla and
   English differ?
4. How are users told when these texts change?

## Consent
5. The sign-up checkbox covers age and mail use only. Must users also actively
   accept the terms and privacy policy? Today there is just a link.
6. A report copies the other person's messages to the database without asking
   them then. Is the notice in the privacy policy enough?
7. Is a self-declared "18+" plus a university mail enough? What is owed when
   someone turns out to be under 18?

## Law in Bangladesh
8. Which current data protection and cyber security laws apply, and what do
   they require (registration, a named officer, breach notice, keeping data in
   the country)?
9. Does a pass key made from an email count as personal data?
10. Is there a duty to report threats, child abuse or other crimes seen in a
    reported chat? To whom, how fast?
11. What must be done when police or a court ask for data? Reports are deleted
    after 90 days: may or must some be kept longer?
12. What liability is there for what users say to each other?

## Retention and deletion
13. Are these periods right: reports 90 days, appeal text 90 days, audit log,
    warnings, events and finished bans 1 year, database backups 30 days?
14. Passes are kept until the user deletes them, even after verification ends.
    Should they expire?
15. "Delete my data" keeps the pass key while a ban is running, and keeps a
    waiting report up to 90 days. Is that allowed?
16. After deletion we keep, for 1 year, the blocks others made against the
    person, their warnings and bans, and the fact that they said they are under
    18, with the pass key and campus, and
    restore them if the same address verifies again. Is this allowed after a
    deletion request? Is 1 year right?
17. Backups hold deleted data for up to 30 days. Is saying so enough?
18. A block made before this change cannot be attributed to one side, so it is
    treated as made by both and kept. Is that acceptable?

## Safety
19. Is an automatic 24-hour suspension after three reports fair without a
    promised review time? Should appeals have a deadline?
20. Check 999, 109 and 1098 against official sources, and call them
    (`config/emergency.json`).
21. May university mail domains be used this way? Is "not an official app" enough?
22. If mail or hosting is outside Bangladesh, may data go there?

## Choosing by gender
23. People may say they are a man or a woman and choose who to meet. It is
    optional, never checked, and kept only on their phone and in server memory.
    Does this need separate consent? Is choosing by gender allowed, and is
    saying "we don't check it" enough if someone lies?
25. The optional camera check guesses man or woman from a face. It runs only in
    the visitor's browser and no picture is sent or kept. If it matches, a
    yes/no goes to server memory and the other person sees "woman, camera
    checked". Is this handling biometric data? Is the short text before the
    camera enough consent? Could the tick mislead someone into trusting a person?
26. A message someone takes back is still shown to our team if the chat is
    reported. Is it enough that the privacy policy says so?

27. The campus is shown in a chat only to someone of the same campus, or when both
    chose to show it; male or female only after a camera check. On a small campus
    that can still point to a person. Is this choice enough?
28. When two people both ask to talk again, the database links their two secret
    keys for up to 90 days after their last chat (no text, no names). It goes when
    one removes it, blocks or deletes their data. Is the privacy policy clear enough?
29. The game has ready questions about religion, marriage, history and darker
    topics. Any can be skipped. Please read `internal/ask/questions.json`: could
    any question be a legal problem?

## The two minutes after deletion
24. After "Delete my data" the pass key and campus stay for 2 minutes even with
    no history, so the last chat can still be reported or blocked. Is that short
    delay allowed if the confirmation says so, as it does now?
