-- MariaDB dump 10.19  Distrib 10.11.6-MariaDB, for debian-linux-gnu (x86_64)
--
-- Host: localhost    Database: gestionale
-- Backup automatico notturno del gestionale. NON lasciare in /var/www !!
-- ------------------------------------------------------

DROP TABLE IF EXISTS `utenti`;
CREATE TABLE `utenti` (
  `id` int(11) NOT NULL AUTO_INCREMENT,
  `utente` varchar(32) NOT NULL,
  `email` varchar(64) NOT NULL,
  `password_md5` char(32) NOT NULL,
  `ruolo` varchar(16) NOT NULL,
  PRIMARY KEY (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

LOCK TABLES `utenti` WRITE;
INSERT INTO `utenti` VALUES
(1,'admin','it@ferri-assicurazioni.example','79446a4546a92eacc83ed9674b3d1e4e','admin'),
(2,'sferri','s.ferri@ferri-assicurazioni.example','0911054d8ad47cc256400031197f3e97','amministrazione'),
(3,'mrossi','m.rossi@ferri-assicurazioni.example','44902a9b24a0162bb1fb69dbb9b16dc2','commerciale');
UNLOCK TABLES;

-- Dump completed on 2026-11-12  2:00:01
