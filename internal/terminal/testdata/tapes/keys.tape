Output "/work/tape/session.mp4"
Set Shell "bash"
Set Width 1690
Set Height 950
Set Padding 0
Set FontFamily "Tudeo Mono"
Set FontSize 24
Set LineHeight 1.2
Set Framerate 30
Set Theme {"background":"#11151d","black":"#2e3436","blue":"#3465a4","brightBlack":"#555753","brightBlue":"#729fcf","brightCyan":"#34e2e2","brightGreen":"#8ae234","brightMagenta":"#ad7fa8","brightRed":"#ef2929","brightWhite":"#eeeeec","brightYellow":"#fce94f","cursor":"#f2f2f2","cyan":"#06989a","foreground":"#f2f2f2","green":"#4e9a06","magenta":"#75507b","name":"tudeo","red":"#cc0000","selection":"#555753","white":"#d3d7cf","yellow":"#c4a000"}
Set TypingSpeed 45ms
Set WaitTimeout 60s
Set WaitPattern /^\$\s*$/
Hide
Type@1ms "source '/work/tape/setup.sh'"
Enter
Wait@120s
Show
Type "tablotui"
Enter
Tab
Sleep 700ms
Down
Sleep 700ms
Type "2"
Sleep 700ms
Type "q"
Sleep 700ms
Wait
Type "ls"
Enter
Wait
