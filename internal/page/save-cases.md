Save cases: what to try on every screen that creates, edits or deletes rows. It runs nothing: go through it with fill, click, check and code snap.

After EACH case compare three things: what was typed, what the row holds, and what the screen shows when the row is opened again. Report facts first (typed 007, stored 7); whether it is a defect depends on the rule of the module.

Set up
1. Create at least three test rows (ZZ_): two that share a value (same group, code or parent) and two with similar names (ZZ_A and ZZ_A_2).
2. If the row has child rows, give children to two of them.
3. Take a picture of the whole table and of its child tables before each case (code snap), and compare all the rows after it (code snap_diff), not only the one you touched.

Cases
- Create: normal values · every option of a status or type, not only the default · leading zeros (007) · upper and lower case · accents and symbols · spaces at the ends · each text at its maximum length · numbers: zero, large, maximum.
- Edit: with a second row in the same group and with child rows alive: save without touching anything · change one field at a time, status and group included, with nothing else in the same save · empty each field that allows it · open a row with every field at its maximum or least common value, save it untouched, and compare · of two fields that must agree, change only one · if the save asks a question, answer no: nothing may be stored.
- Delete: the row with the shortest name when others start with it (ZZ_A with ZZ_A_2 alive), not the longest · with child rows · a child that another row also has.
- After another save: open the form for a new row right after creating or editing: every field is back to its default.
- Always: rows that share a value stay the same · child rows stay the same · open the row again and compare every field.

Report
- Each difference: what was done → what was expected → what was stored.
- Not tried: every case of this list that was skipped, and why.
