# Open legal questions

The community rules, privacy policy and terms (`web/src/legal.ts`) are drafts
written to match the code. No lawyer has seen them. Settle these before anyone
outside testing uses the app.

## Missing from the drafts
1. Who runs MeetMate? No name, address or contact is given anywhere.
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
    waiting report up to 90 days. Is that allowed? Backups can hold deleted data
    for up to 30 days; the delete confirmation does not say so.

## Safety
16. Is an automatic 24-hour suspension after three reports fair without a
    promised review time? Should appeals have a deadline?
17. Check 999, 109 and 1098 against official sources, and call them
    (`config/emergency.json`).
18. May university mail domains be used this way? Is "not an official app" enough?
19. If mail or hosting is outside Bangladesh, may data go there?
