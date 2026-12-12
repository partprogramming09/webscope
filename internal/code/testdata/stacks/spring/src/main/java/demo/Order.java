package demo;

import jakarta.persistence.*;

@Entity
@Table(name = "orders")
public class Order {
    @Id
    private Long id;

    @Column(name = "total")
    private Double total;

    public void setTotal(Double total) { this.total = total; }
}
