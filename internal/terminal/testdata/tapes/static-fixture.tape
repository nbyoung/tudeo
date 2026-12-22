Output "/work/tape/discard.mp4"
Set Shell "bash"
Set Width 1536
Set Height 864
Set Padding 0
Set FontFamily "Tudeo Mono"
Set FontSize 31
Set LineHeight 1.2
Set Framerate 30
Set Theme {"background":"#102030","black":"#000001","blue":"#0000cc","brightBlack":"#111111","brightBlue":"#0000ff","brightCyan":"#00ffff","brightGreen":"#00ff00","brightMagenta":"#ff00ff","brightRed":"#ff0000","brightWhite":"#ffffff","brightYellow":"#ffff00","cursor":"#e0e0d0","cyan":"#00cccc","foreground":"#e0e0d0","green":"#00cc00","magenta":"#cc00cc","name":"tudeo","red":"#cc0000","selection":"#111111","white":"#cccccc","yellow":"#cccc00"}
Hide
Type@1ms "source '/work/tape/show.sh'"
Enter
Wait@10s /tudeo-ready$/
Show
Sleep 200ms
Screenshot "/work/tape/still.png"
