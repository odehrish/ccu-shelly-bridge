#!/bin/tclsh
# Leitet Anfragen der Oberflaeche an den Dienst der CCU Shelly Bridge (nur lokal erreichbar) weiter.
fconfigure stdin -translation binary
fconfigure stdout -translation binary

set qs ""
catch { set qs $env(QUERY_STRING) }
set method GET
catch { set method $env(REQUEST_METHOD) }
if {$method != "POST"} { set method GET }
set body ""
if {$method == "POST"} {
  set len 0
  catch { set len $env(CONTENT_LENGTH) }
  if {[string is integer -strict $len] && $len > 0 && $len < 1048576} { set body [read stdin $len] }
}

if {[catch {
  set s [socket 127.0.0.1 2053]
  fconfigure $s -translation binary
  puts -nonewline $s "$method /api?$qs HTTP/1.0\r\nHost: 127.0.0.1\r\nContent-Type: application/json\r\nContent-Length: [string length $body]\r\n\r\n$body"
  flush $s
  set resp [read $s]
  close $s
} err]} {
  puts -nonewline "Status: 503 Service Unavailable\r\nContent-Type: application/json\r\nCache-Control: no-store\r\n\r\n"
  puts -nonewline {{"error":"Der Dienst der CCU Shelly Bridge l\u00e4uft nicht. Bitte die Zentrale einmal neu starten (Einstellungen \u2192 Systemsteuerung \u2192 Zentrale neu starten)."}}
  exit 0
}

set i [string first "\r\n\r\n" $resp]
if {$i < 0} {
  puts -nonewline "Status: 502 Bad Gateway\r\nContent-Type: application/json\r\n\r\n{\"error\":\"Ungueltige Antwort\"}"
  exit 0
}
set code 200
regexp {^HTTP/1\.[01] (\d+)} [string range $resp 0 $i] -> code
puts -nonewline "Status: $code\r\nContent-Type: application/json; charset=utf-8\r\nCache-Control: no-store\r\n\r\n"
puts -nonewline [string range $resp [expr {$i + 4}] end]
