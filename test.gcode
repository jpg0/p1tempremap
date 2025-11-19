; Start of G-code
M140 S57 ; Set bed temp to 60
M104 S200 ; Set hotend temp
G28 ; Home
M190 S57 ; Wait for bed temp 60
M109 S200 ; Wait for hotend temp
; End of G-code
M140 S48
M190 S48
