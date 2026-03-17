create database vogo;

CREATE USER 'vogo'@'%' IDENTIFIED BY '123456';

grant select,insert,update,delete,create on vogo.* to vogo;

flush  privileges;
